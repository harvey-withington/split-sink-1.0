package syncer

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/keep"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// syncFolder brings a cloud folder and its Drive folder in line. unnamed says
// why it has no place in Drive, if it hasn't.
func (s *Syncer) syncFolder(ctx context.Context, p *project.Project, r project.Route, unnamed error) {
	root := s.Listed(p.Root)
	set := func(change func(*Folder)) { s.updateFolder(root, r.Path, change) }
	fail := func(problem *Problem) {
		set(func(f *Folder) { f.Status, f.Problem = Failed, problem })
	}
	if r.RemotePath == "" {
		if unnamed == nil {
			unnamed = errNoDriveFolder
		}
		fail(problemOf(unnamed))
		return
	}
	want := s.askedOf(root)
	answer, choices := want.answers[r.Path], want.choices[r.Path]
	dir := folderOf(p.Root, r)
	// Renamed, moved or deleted, and only the user knows which. A folder that
	// was never here, as after a git clone, is simply downloaded.
	if missing(dir) && answer == "" && cloud.HasSynced(p.Private(), r.Account, r.RemotePath) {
		fail(&Problem{Code: FolderMissing, Detail: dir})
		return
	}

	set(func(f *Folder) { f.Status = Syncing })
	if !missing(dir) {
		if err := keep.Folders(dir, keep.Rules{Ignored: junk}); err != nil {
			fail(problemOf(err))
			return
		}
	}
	var result cloud.Result
	err := s.repeat(ctx, func() (err error) {
		stamp := s.nextStamp()
		result, err = s.cloud.Sync(ctx, cloud.Job{
			Account: r.Account, Folder: dir, RemotePath: r.RemotePath,
			Private: p.Private(), Previous: p.Previous(r, stamp), PreviousHere: p.PreviousHere(r, stamp),
			Choices: choices, Restore: answer == Restore, Delete: answer == Delete,
		}, func(progress cloud.Progress) {
			set(func(f *Folder) { f.Progress = progress })
		})
		return err
	})
	if ctx.Err() == nil && err == nil {
		s.used(root, r.Path, choices, result.InUse)
		s.ask(root, func(a *asked) {
			if a.answers[r.Path] == answer {
				delete(a.answers, r.Path)
			}
		})
	}
	conflicts := s.unanswered(root, r.Path, result.Conflicts)
	set(func(f *Folder) {
		f.InUse, f.Conflicts, f.Emptied = append([]string{}, result.InUse...), conflicts, result.Emptied
		switch {
		case ctx.Err() != nil:
			f.Status = Queued
		case errors.Is(err, cloud.ErrNotInDrive):
			f.Status, f.Problem = Failed, &Problem{Code: NotInDrive, Detail: r.Account}
		case err != nil:
			f.Status, f.Problem = Failed, problemOf(err)
		case len(result.Conflicts) > 0 || result.Emptied != "":
			f.Status = Asking
		case len(result.InUse) > 0:
			f.Status = WillRetry
		default:
			f.Status = Synced
		}
	})
}

// junk picks out the files that aren't synced with Drive.
func junk(paths []string) (map[string]bool, error) {
	ignored := map[string]bool{}
	for _, p := range paths {
		ignored[p] = cloud.IsJunk(path.Base(p))
	}
	return ignored, nil
}

// repeat tries again while the network may come back.
func (s *Syncer) repeat(ctx context.Context, try func() error) error {
	for attempt := 0; ; attempt++ {
		err := try()
		if err == nil || attempt == len(s.waits) || !cloud.Temporary(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(s.waits[attempt]):
		}
	}
}

// nextStamp is the time for a folder of old versions, never the same twice: a
// second old version of a file would replace the first.
func (s *Syncer) nextStamp() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Truncate(time.Second)
	if !now.After(s.stamp) {
		now = s.stamp.Add(time.Second)
	}
	s.stamp = now
	return now
}

// folderOf is where a routed folder is on this PC.
func folderOf(root string, r project.Route) string {
	return filepath.Join(root, filepath.FromSlash(r.Path))
}

// missing reports whether a routed folder is gone from this PC.
func missing(path string) bool {
	info, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir()
}

// foldersOf lists p's folders. Those that need no copying are in state local.
func foldersOf(p *project.Project, local Status) []Folder {
	folders := make([]Folder, 0, len(p.Routes))
	for _, r := range p.Routes {
		f := newFolder(r.Path, r.To, r.Account)
		f.Status = local
		if r.To == project.Cloud && local == Synced {
			f.Status = Queued
		}
		folders = append(folders, f)
	}
	return folders
}

func newFolder(path string, to project.Destination, account string) Folder {
	return Folder{Path: path, To: to, Account: account, InUse: []string{}, Conflicts: noConflicts()}
}

// updateFolder changes a folder's state, if it is still in the project.
func (s *Syncer) updateFolder(root, path string, change func(*Folder)) {
	s.update(root, func(state *Project) {
		if i := slices.IndexFunc(state.Folders, func(f Folder) bool { return f.Path == path }); i >= 0 {
			change(&state.Folders[i])
		}
	})
}
