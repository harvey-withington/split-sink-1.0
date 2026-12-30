package cloud

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/accounting"
	"github.com/rclone/rclone/fs/hash"
	"github.com/rclone/rclone/fs/walk"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
	"github.com/harvey-withington/split-sink-1.0/app/internal/keep"
)

// session is one sync of one folder.
type session struct {
	ctx context.Context
	// aside is for moving old versions out of the way, which isn't progress.
	aside context.Context
	job   Job
	file  string // of the memory
	// arriving holds downloads until they are complete.
	arriving string

	here, there, incoming fs.Fs
	oldHere, oldThere     fs.Fs

	by        comparer
	markerSum string // of a file that keeps an empty folder
	// stillThere is an error if the place that the files go to isn't there, or
	// isn't the same one any more.
	stillThere func() error

	mu     sync.Mutex // for what follows
	known  memory
	result Result
}

func open(ctx context.Context, job Job, there, previous string, stillThere func() error) (*session, error) {
	file := memoryFile(job.Private, job.Account, job.RemotePath)
	s := &session{ctx: ctx, aside: withCounters(ctx), job: job, file: file, stillThere: stillThere, arriving: strings.TrimSuffix(file, ".json") + ".incoming"}
	if err := errors.Join(makePrivate(job.Private), os.RemoveAll(s.arriving)); err != nil {
		return nil, err
	}
	for path, f := range map[string]*fs.Fs{
		job.Folder: &s.here, there: &s.there, s.arriving: &s.incoming, job.PreviousHere: &s.oldHere, previous: &s.oldThere,
	} {
		var err error
		if *f, err = fs.NewFs(ctx, path); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	var err error
	s.by = newComparer(ctx, s.here, s.there)
	sums, err := hash.StreamTypes(strings.NewReader(keep.Text), hash.NewHashSet(s.by.sum))
	if err != nil {
		return nil, err
	}
	s.markerSum = sums[s.by.sum]
	s.known, err = loadMemory(s.file, job.place)
	return s, err
}

func (s *session) close() error { return os.RemoveAll(s.arriving) }

// list finds every file in f. found is false if there is no such folder. Any
// doubt about the list is an error: a file missing from it would be deleted
// on the other side.
func (s *session) list(f fs.Fs) (files map[string]fs.Object, found bool, err error) {
	files = map[string]fs.Object{}
	ctx := withCounters(s.ctx)
	var mu sync.Mutex
	var clash error
	err = walk.ListR(ctx, f, "", false, -1, walk.ListObjects, func(entries fs.DirEntries) error {
		mu.Lock()
		defer mu.Unlock()
		entries.ForObject(func(o fs.Object) {
			if o.Size() < 0 {
				return // a Google document, which isn't a file
			}
			if other := files[keyOf(o.Remote())]; other != nil {
				clash = fmt.Errorf("%s and %s have the same name to Windows; rename one of them in the cloud", other.Remote(), o.Remote())
			}
			files[keyOf(o.Remote())] = o
		})
		return nil
	})
	if errors.Is(err, fs.ErrorDirNotFound) {
		return files, false, nil
	}
	if err == nil {
		// Files that couldn't be looked at are left out and only counted.
		err = accounting.Stats(ctx).GetLastError()
	}
	return files, true, cmp.Or(err, clash)
}

// real counts the files that aren't there just to keep a folder: with only
// those left, it has been emptied.
func real[T any](files map[string]T) int {
	n := 0
	for key := range files {
		if path.Base(key) != keep.Name {
			n++
		}
	}
	return n
}

// plan compares the two sides and says what to do, in order of path.
func (s *session) plan() ([]step, error) {
	here, foundHere, err := s.list(s.here)
	if err != nil {
		return nil, err
	}
	there, foundThere, err := s.list(s.there)
	if err != nil {
		return nil, err
	}
	if real(there) == 0 {
		// A share that has just gone looks empty.
		if err := s.stillThere(); err != nil {
			return nil, err
		}
	}
	if !foundHere && !foundThere {
		return nil, ErrNotInDrive
	}
	if s.job.Restore {
		s.known = memory{} // so nothing counts as deleted
	}
	if real(s.known) > 1 && !s.job.Delete {
		switch {
		case real(here) == 0 && real(there) > 0:
			s.result.Emptied = EmptiedHere
			return nil, nil
		case real(there) == 0 && real(here) > 0:
			s.result.Emptied = EmptiedThere
			return nil, nil
		}
	}
	if !foundHere && !s.job.Delete {
		if err := os.MkdirAll(s.job.Folder, 0o755); err != nil { // it may be empty in Drive
			return nil, err
		}
	}

	keys := map[string]bool{}
	for key := range here {
		keys[key] = true
	}
	for key := range there {
		keys[key] = true
	}
	for key := range s.known {
		keys[key] = true
	}
	var steps []step
	for key := range keys {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		st, err := s.consider(key, here[key], there[key])
		if err != nil {
			return nil, err
		}
		if st.do != nothing {
			steps = append(steps, st)
		}
	}
	slices.SortFunc(steps, func(a, b step) int { return strings.Compare(a.path, b.path) })
	slices.Sort(s.result.InUse)
	slices.SortFunc(s.result.Conflicts, func(a, b conflict.File) int { return strings.Compare(a.Path, b.Path) })
	return steps, nil
}

// consider decides about one file, and deals with what needs no copying.
func (s *session) consider(key string, here, there fs.Object) (step, error) {
	st := step{here: here, there: there}
	switch {
	case here != nil:
		st.path = here.Remote()
	case there != nil:
		st.path = there.Remote()
	}
	var known *remembered
	if k, ok := s.known[key]; ok {
		known = &k
	}
	c, err := s.by.compare(s.ctx, here, there, known)
	if isInUse(err) {
		s.result.InUse = append(s.result.InUse, st.path)
		return step{}, nil
	}
	if err != nil {
		return step{}, fmt.Errorf("%s: %w", st.path, err)
	}
	switch do := settle(decide(c), s.job.Choices[st.path]); do {
	case remember:
		return step{}, s.remember(here, there)
	case forget:
		delete(s.known, key)
	case ask:
		s.result.Conflicts = append(s.result.Conflicts, conflict.File{
			Path:  st.path,
			Here:  conflict.Version{Time: here.ModTime(s.ctx), Size: here.Size()},
			There: conflict.Version{Time: there.ModTime(s.ctx), Size: there.Size()},
		})
	default:
		st.do = do
		return st, nil
	}
	return step{}, nil
}
