package cloud

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/accounting"
	"github.com/rclone/rclone/fs/operations"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
	"github.com/harvey-withington/split-sink-1.0/app/internal/keep"
)

// errMeanwhile means a file changed after it was compared, so the decision
// about it may be wrong. It is for next time.
var errMeanwhile = errors.New("the file changed during the sync")

// tally adds up what has been done.
type tally struct {
	mu    sync.Mutex
	total Progress
	files int64
}

func (t *tally) done() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.files++
}

// progress counts bytes as they go, also those of a copy that is repeated.
func (t *tally) progress(ctx context.Context) Progress {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.total
	p.Files, p.Bytes = t.files, min(accounting.Stats(ctx).GetBytes(), t.total.TotalBytes)
	if p.Files == p.TotalFiles {
		p.Bytes = p.TotalBytes // the count of the last file can come late
	}
	return p
}

// run does the steps: the copies, several at once, and then the deletions.
// Trouble with one file doesn't stop the others, unless it would hit them all.
func (s *session) run(steps []step, report func(Progress)) error {
	var copies, deletions []step
	t := &tally{}
	for _, st := range steps {
		switch st.do {
		case upload:
			t.total.TotalFiles++
			t.total.TotalBytes += st.here.Size()
			copies = append(copies, st)
		case download:
			t.total.TotalFiles++
			t.total.TotalBytes += st.there.Size()
			copies = append(copies, st)
		case keepBoth: // one down, and both up
			t.total.TotalFiles++
			t.total.TotalBytes += st.here.Size() + 2*st.there.Size()
			copies = append(copies, st)
		default:
			deletions = append(deletions, st)
		}
	}

	stop := make(chan struct{})
	var reporting sync.WaitGroup
	reporting.Go(func() {
		ticker := time.NewTicker(progressEvery)
		defer ticker.Stop()
		for {
			report(t.progress(s.ctx))
			select {
			case <-ticker.C:
			case <-stop:
				return
			}
		}
	})
	err := s.each(copies, t.done)
	if err == nil {
		err = s.each(deletions, func() {})
	}
	close(stop)
	reporting.Wait()
	report(t.progress(s.ctx))
	return err
}

// each does steps, several at once, and returns the first error that matters.
func (s *session) each(steps []step, done func()) error {
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	next := make(chan step)
	var workers sync.WaitGroup
	var mu sync.Mutex
	var first error
	for range min(transfers, len(steps)) {
		workers.Go(func() {
			for st := range next {
				err := s.do(ctx, st)
				mu.Lock()
				switch {
				case err == nil:
					done()
				case ctx.Err() != nil:
				case isInUse(err) || errors.Is(err, errMeanwhile):
					s.result.InUse = append(s.result.InUse, st.path)
				default:
					if first == nil {
						first = fmt.Errorf("%s: %w", st.path, err)
					}
					if Temporary(err) || errors.Is(signInError(err), ErrSignInAgain) {
						cancel()
					}
				}
				mu.Unlock()
			}
		})
	}
feed:
	for _, st := range steps {
		select {
		case next <- st:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	workers.Wait()
	slices.Sort(s.result.InUse)
	if err := s.ctx.Err(); err != nil {
		return err
	}
	return first
}

func (s *session) do(ctx context.Context, st step) error {
	switch st.do {
	case upload:
		return s.upload(ctx, st)
	case download:
		return s.download(ctx, st)
	case keepBoth:
		return s.keepBoth(ctx, st)
	case deleteHere:
		return s.deleteHere(st)
	case deleteThere:
		return s.deleteThere(st)
	}
	return nil
}

// upload replaces the file in the cloud only once the new one is complete, after
// putting a copy of the old one aside.
func (s *session) upload(ctx context.Context, st step) error {
	in, err := st.here.Open(ctx) // before anything is done in the cloud
	if err != nil {
		return err
	}
	if err := in.Close(); err != nil {
		return err
	}
	name := st.path
	if st.there != nil {
		if err := s.by.unchangedThere(ctx, s.there, st.there); err != nil {
			return err
		}
		name = st.there.Remote()
		if _, err := operations.Copy(s.aside, s.oldThere, nil, name, st.there); err != nil {
			return err
		}
	}
	var sent fs.Object
	if s.by.inPieces {
		if sent, err = operations.Copy(ctx, s.there, nil, name+partialSuffix, st.here); err == nil {
			sent, err = operations.Move(s.aside, s.there, nil, name, sent) // in place of the old one
		}
	} else {
		sent, err = operations.Copy(ctx, s.there, st.there, name, st.here)
	}
	if err != nil {
		return err
	}
	return s.remember(st.here, sent)
}

// download replaces the file here only once the new one is complete.
func (s *session) download(ctx context.Context, st step) error {
	arrived, err := operations.Copy(ctx, s.incoming, nil, st.there.Remote(), st.there)
	if err != nil {
		return err
	}
	if st.here == nil {
		if err := absent(ctx, s.here, st.path); err != nil {
			return err
		}
	} else if err := s.putAside(ctx, st.here); err != nil {
		return err
	}
	placed, err := operations.Move(s.aside, s.here, nil, st.path, arrived)
	if err != nil {
		return err
	}
	return s.remember(placed, st.there)
}

// keepBoth gives the file from the cloud a new name, on both sides, and then lets
// the one here take its place.
func (s *session) keepBoth(ctx context.Context, st step) error {
	arrived, err := operations.Copy(ctx, s.incoming, nil, st.there.Remote(), st.there)
	if err != nil {
		return err
	}
	name := conflict.CopyName(st.path, s.job.label(), func(name string) bool {
		return absent(ctx, s.here, name) != nil || absent(ctx, s.there, name) != nil
	})
	placed, err := operations.Move(s.aside, s.here, nil, name, arrived)
	if err != nil {
		return err
	}
	if err := s.upload(ctx, step{path: name, here: placed}); err != nil {
		return err
	}
	return s.upload(ctx, st)
}

func (s *session) deleteHere(st step) error {
	// Lists can be behind, so ask for this very file.
	if err := absent(s.aside, s.there, st.path); err != nil {
		return err
	}
	// Nor is a file there when a share or a drive has just gone.
	if err := s.stillThere(); err != nil {
		return err
	}
	if s.isMarker(st.path) {
		if err := st.here.Remove(s.aside); err != nil {
			return err
		}
	} else if err := s.putAside(s.aside, st.here); err != nil {
		return err
	}
	for dir := path.Dir(st.path); dir != "."; dir = path.Dir(dir) {
		if s.here.Rmdir(s.aside, dir) != nil {
			break // it isn't empty
		}
	}
	s.forget(st.path)
	return nil
}

func (s *session) deleteThere(st step) error {
	if err := absent(s.aside, s.here, st.path); err != nil {
		return err
	}
	if err := s.by.unchangedThere(s.aside, s.there, st.there); err != nil {
		return err
	}
	// Its folder stays, even if it is empty now: it may hold files that aren't
	// shown to us.
	if s.isMarker(st.path) {
		if err := st.there.Remove(s.aside); err != nil {
			return err
		}
	} else if _, err := operations.Move(s.aside, s.oldThere, nil, st.there.Remote(), st.there); err != nil {
		return err
	}
	s.forget(st.path)
	return nil
}

// isMarker reports whether a file that is about to be deleted is one of ours
// that keeps an empty folder. Nobody misses those, so no old copy is kept.
func (s *session) isMarker(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	known, found := s.known[keyOf(name)]
	return found && path.Base(name) == keep.Name && known.Size == int64(len(keep.Text)) && s.by.recall(&known) == s.markerSum
}

// putAside moves a file on this PC to the replaced and deleted ones.
func (s *session) putAside(ctx context.Context, here fs.Object) error {
	if err := unchanged(ctx, s.here, here, 0); err != nil {
		return err
	}
	_, err := operations.Move(s.aside, s.oldHere, nil, here.Remote(), here)
	return err
}

// unchanged checks that a file is as it was when it was compared.
func unchanged(ctx context.Context, f fs.Fs, before fs.Object, window time.Duration) error {
	now, err := f.NewObject(ctx, before.Remote())
	if isNotFound(err) {
		return errMeanwhile
	}
	if err != nil {
		return err
	}
	if now.Size() != before.Size() || !within(now.ModTime(ctx), before.ModTime(ctx), window) {
		return errMeanwhile
	}
	return nil
}

// absent checks that there is no such file.
func absent(ctx context.Context, f fs.Fs, name string) error {
	_, err := f.NewObject(ctx, name)
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return errMeanwhile
}

func isNotFound(err error) bool {
	return errors.Is(err, fs.ErrorObjectNotFound) || errors.Is(err, fs.ErrorDirNotFound)
}

func (s *session) remember(here, there fs.Object) error {
	file := remembered{
		Path: here.Remote(), Size: here.Size(), Here: here.ModTime(s.ctx), There: there.ModTime(s.ctx), Hash: s.by.sum.String(),
	}
	var err error
	if file.Sum, err = s.by.sumOf(s.ctx, here, there); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known[keyOf(file.Path)] = file
	return nil
}

func (s *session) forget(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.known, keyOf(name))
}
