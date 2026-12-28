package syncer

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// sync brings one project up to date. Trouble with one folder doesn't stop the
// others.
func (s *Syncer) sync(ctx context.Context, root string) {
	s.update(root, func(state *Project) { *state = Project{Folders: starting(state.Folders)} })
	fail := func(err error) {
		if err != nil && ctx.Err() == nil {
			s.update(root, func(state *Project) { state.Problems = append(state.Problems, *problemOf(err)) })
		}
	}
	if p, err := s.prepare(ctx, root); err != nil {
		fail(err)
	} else {
		s.update(root, func(state *Project) {
			before := state.Folders
			state.Folders = foldersOf(p, Synced)
			for i, f := range state.Folders {
				if old := slices.IndexFunc(before, func(o Folder) bool { return o.Path == f.Path }); old >= 0 {
					state.Folders[i].Tracked = before[old].Tracked // until it is counted again
				}
			}
		})
		repo, err := s.openRepo(ctx, root)
		fail(err)
		ignored := err == nil
		for _, r := range p.Routes {
			if r.To == project.Cloud {
				s.upload(ctx, root, p, r)
			}
			if repo != nil && ctx.Err() == nil {
				fail(s.git(ctx, repo, root, r.Path, ignored))
			}
		}
		if repo != nil && ctx.Err() == nil {
			fail(push(ctx, repo))
		}
	}
	s.conclude(ctx, root)
}

// starting is what to show of the folders until the project has been read and
// Drive has answered, which takes seconds: the same ones, with the first upload
// looking for changes.
func starting(folders []Folder) []Folder {
	first := true
	for i, f := range folders {
		next := newFolder(f.Path, f.To, f.Account, f.InDrive)
		next.Status, next.Tracked = f.Status, f.Tracked
		if f.To == project.Cloud {
			next.Status = Queued
			if first {
				next.Status, first = Syncing, false
			}
		}
		folders[i] = next
	}
	return folders
}

// settle gives the folders that a sync didn't get to another status.
func settle(state *Project, status Status) {
	for i, f := range state.Folders {
		if f.Status == Syncing || f.Status == Downloading || f.Status == Queued {
			state.Folders[i].Status = status
		}
	}
}

// prepare loads a project and settles where its cloud folders go.
func (s *Syncer) prepare(ctx context.Context, root string) (*project.Project, error) {
	s.choosing.Lock()
	defer s.choosing.Unlock()
	for {
		p, err := project.Load(root)
		if err != nil {
			return nil, err
		}
		if p.ReadOnly {
			return nil, project.ErrReadOnly
		}
		// Before Complete, as a copied folder mustn't choose or make anything.
		if err := s.identify(p); err != nil {
			return nil, err
		}
		changed, err := p.Complete(func(account, remotePath string) (bool, error) {
			return s.cloud.Exists(ctx, account, remotePath)
		}, func(r project.Route) bool { return !unnamed(p, r) })
		if err != nil || !changed {
			return p, err
		}
		// Made now and not by the first upload, so that no other project can
		// choose the same ones in between.
		for _, r := range p.Routes {
			if r.To == project.Cloud && r.RemotePath != "" {
				if err := s.cloud.MakeFolder(ctx, r.Account, r.RemotePath); err != nil {
					return nil, err
				}
			}
		}
		if err := s.keep(p); err != nil {
			return nil, err
		}
		// Once more, as the user may have added a folder meanwhile.
	}
}

// keep saves what Complete chose, along with any change made since p was read.
func (s *Syncer) keep(p *project.Project) error {
	s.files.Lock()
	defer s.files.Unlock()
	latest, err := project.Load(p.Root)
	if err != nil {
		return err
	}
	latest.Adopt(p)
	return latest.Save()
}

func newFolder(path string, to project.Destination, account string, inDrive bool) Folder {
	return Folder{Path: path, To: to, Account: account, InUse: []string{}, Newer: []string{}, Differs: []string{}, InDrive: inDrive}
}

// folderOf is where a routed folder is on this PC.
func folderOf(root string, r project.Route) string {
	return filepath.Join(root, filepath.FromSlash(r.Path))
}

// foldersOf lists p's folders. Those that need no upload are in state local.
func foldersOf(p *project.Project, local Status) []Folder {
	folders := make([]Folder, 0, len(p.Routes))
	for _, r := range p.Routes {
		f := newFolder(r.Path, r.To, r.Account, r.RemotePath != "")
		f.Status = local
		if r.To == project.Cloud && local == Synced {
			f.Status = Queued
		}
		folders = append(folders, f)
	}
	return folders
}

// openRepo reads the project file again, as its folders may have changed.
func (s *Syncer) openRepo(ctx context.Context, root string) (*gitrepo.Repo, error) {
	s.files.Lock()
	defer s.files.Unlock()
	p, err := project.Load(root)
	if err != nil {
		return nil, err
	}
	return openRepo(ctx, p)
}

// openRepo is the project's repository with its ignore rules up to date, or
// nil if it has none or git isn't installed: the cloud works without.
func openRepo(ctx context.Context, p *project.Project) (*gitrepo.Repo, error) {
	repo, err := gitrepo.Open(ctx, p.Root)
	if errors.Is(err, gitrepo.ErrNotRepo) || errors.Is(err, gitrepo.ErrGitMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return repo, repo.Ignore(ctx, p.OutsideGit())
}

// updateFolder changes a folder's state, if it is still in the project.
func (s *Syncer) updateFolder(root, path string, change func(*Folder)) {
	s.update(root, func(state *Project) {
		for i := range state.Folders {
			if state.Folders[i].Path == path {
				change(&state.Folders[i])
			}
		}
	})
}

// upload copies the cloud folder of route r.
func (s *Syncer) upload(ctx context.Context, root string, p *project.Project, r project.Route) {
	set := func(change func(*Folder)) { s.updateFolder(root, r.Path, change) }
	dir := folderOf(root, r)
	// Renamed or moved, or not downloaded yet. The cloud copy stays as it is.
	if missing(dir) {
		set(func(f *Folder) { f.Status, f.Problem = Failed, &Problem{Code: FolderMissing, Detail: dir} })
		return
	}
	if r.RemotePath == "" { // the folder came back since prepare looked
		set(func(f *Folder) { f.Status, f.Problem = Failed, problemOf(errNoDriveFolder) })
		return
	}
	s.mu.Lock()
	replace := slices.Contains(s.replace[root], r.Path)
	s.mu.Unlock()
	set(func(f *Folder) { f.Status = Syncing })
	var left cloud.Left
	err := s.repeat(ctx, func() (err error) {
		job := cloud.Copy{Account: r.Account, Folder: dir, RemotePath: r.RemotePath, Previous: p.Previous(r, s.nextStamp()), Replace: replace}
		left, err = s.cloud.Upload(ctx, job, func(progress cloud.Progress) {
			set(func(f *Folder) { f.Progress = progress })
		})
		return err
	})
	set(func(f *Folder) {
		f.InUse, f.Newer = append(f.InUse, left.InUse...), append(f.Newer, left.Newer...)
		switch {
		case ctx.Err() != nil:
			f.Status = Queued
		case err != nil:
			f.Status, f.Problem = Failed, problemOf(err)
		case len(left.Newer) > 0:
			f.Status, f.Problem = Failed, &Problem{Code: NewerInDrive}
		case len(left.InUse) > 0:
			f.Status = WillRetry
		default:
			f.Status = Synced
		}
	})
}

// repeat tries copy again while the network may come back.
func (s *Syncer) repeat(ctx context.Context, copy func() error) error {
	for attempt := 0; ; attempt++ {
		err := copy()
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

// git counts the files of a routed folder that are still in git, after taking
// them out if that was asked for and they are safely in the cloud. Unless git
// ignores the folder, the next version would only put them back.
func (s *Syncer) git(ctx context.Context, repo *gitrepo.Repo, root, folder string, ignored bool) error {
	s.mu.Lock()
	synced := slices.ContainsFunc(s.states[root].Folders, func(f Folder) bool { return f.Path == folder && f.Status == Synced })
	asked := slices.Contains(s.untrack[root], folder)
	s.mu.Unlock()
	s.files.Lock()
	defer s.files.Unlock()
	var problem error
	if asked && synced && ignored {
		problem = repo.Untrack(ctx, folder)
	}
	n, err := repo.Tracked(ctx, folder)
	if err == nil {
		s.updateFolder(root, folder, func(f *Folder) { f.Tracked = n })
	}
	return errors.Join(problem, err)
}

// push sends the versions already saved. It never makes one.
func push(ctx context.Context, repo *gitrepo.Repo) error {
	if found, err := repo.HasRemote(ctx); err != nil || !found {
		return err
	}
	return repo.Push(ctx)
}

// conclude sums a sync up.
func (s *Syncer) conclude(ctx context.Context, root string) {
	if ctx.Err() != nil {
		s.update(root, func(state *Project) {
			state.Status = Idle
			settle(state, Queued)
		})
		return // it didn't get to the end
	}
	var status Status
	s.update(root, func(state *Project) {
		settle(state, Idle)
		state.Status = Synced
		if slices.ContainsFunc(state.Folders, func(f Folder) bool { return f.Status == WillRetry }) {
			state.Status = WillRetry
		}
		if len(state.Problems) > 0 || slices.ContainsFunc(state.Folders, func(f Folder) bool { return f.Status == Failed }) {
			state.Status = Failed
		}
		status = state.Status
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	// A request that couldn't be met isn't kept: the user would no longer
	// expect it. One made since belongs to the sync that is queued.
	if !slices.Contains(s.queue, job{root: root}) {
		delete(s.untrack, root)
		delete(s.replace, root)
	}
	if i := indexOf(s.known, root); i >= 0 && status == Synced {
		projects := slices.Clone(s.known)
		projects[i].LastSync = time.Now().Truncate(time.Second)
		if err := s.saveLocked(projects); err != nil {
			state := s.states[root]
			state.Status, state.Problems = Failed, append(state.Problems, *problemOf(err))
			s.states[root] = state
		}
	}
}
