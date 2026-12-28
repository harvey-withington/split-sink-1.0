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
	s.update(root, func(state *Project) { *state = Project{} })
	fail := func(err error) {
		if err != nil && ctx.Err() == nil {
			s.update(root, func(state *Project) { state.Problems = append(state.Problems, *problemOf(err)) })
		}
	}
	if p, err := s.prepare(ctx, root); err != nil {
		fail(err)
	} else {
		s.update(root, func(state *Project) { state.Folders = foldersOf(p) })
		repo, err := openRepo(ctx, p)
		fail(err)
		ignored := err == nil
		for i, r := range p.Routes {
			if r.To == project.Cloud {
				s.upload(ctx, p, i)
			}
			if repo != nil && ctx.Err() == nil {
				fail(s.git(ctx, repo, root, i, r.Path, ignored))
			}
		}
		if repo != nil && ctx.Err() == nil {
			fail(push(ctx, repo))
		}
	}
	s.conclude(ctx, root)
}

// prepare loads a project and settles where its cloud folders go.
func (s *Syncer) prepare(ctx context.Context, root string) (*project.Project, error) {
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
	})
	if err != nil || !changed {
		return p, err
	}
	// Made now and not by the first upload, so that no other project can
	// choose the same ones in between.
	for _, r := range p.Routes {
		if r.To == project.Cloud {
			if err := s.cloud.MakeFolder(ctx, r.Account, r.RemotePath); err != nil {
				return nil, err
			}
		}
	}
	if err := p.Save(); err != nil {
		return nil, err
	}
	return p, s.identify(p)
}

func foldersOf(p *project.Project) []Folder {
	folders := make([]Folder, 0, len(p.Routes))
	for _, r := range p.Routes {
		f := Folder{Path: r.Path, To: r.To, Account: r.Account, Status: Synced, InUse: []string{}}
		if r.To == project.Cloud {
			f.Status = Queued
		}
		folders = append(folders, f)
	}
	return folders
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

// upload copies the cloud folder of route i.
func (s *Syncer) upload(ctx context.Context, p *project.Project, i int) {
	r := p.Routes[i]
	set := func(change func(*Folder)) {
		s.update(p.Root, func(state *Project) { change(&state.Folders[i]) })
	}
	dir := filepath.Join(p.Root, filepath.FromSlash(r.Path))
	// Renamed or moved, most likely. The cloud copy stays as it is.
	if missing(dir) {
		set(func(f *Folder) { f.Status, f.Problem = Failed, &Problem{Code: FolderMissing, Detail: dir} })
		return
	}
	set(func(f *Folder) { f.Status = Syncing })
	var inUse []string
	var err error
	for attempt := 0; ; attempt++ {
		job := cloud.Copy{Account: r.Account, Folder: dir, RemotePath: r.RemotePath, Previous: p.Previous(r, s.nextStamp())}
		inUse, err = s.cloud.Upload(ctx, job, func(progress cloud.Progress) {
			set(func(f *Folder) { f.Progress = progress })
		})
		if err == nil || attempt == len(s.waits) || !cloud.Temporary(err) {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(s.waits[attempt]):
		}
		if ctx.Err() != nil {
			break
		}
	}
	set(func(f *Folder) {
		f.InUse = append(f.InUse, inUse...)
		switch {
		case ctx.Err() != nil:
			f.Status = Queued
		case err != nil:
			f.Status, f.Problem = Failed, problemOf(err)
		case len(inUse) > 0:
			f.Status = WillRetry
		default:
			f.Status = Synced
		}
	})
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
func (s *Syncer) git(ctx context.Context, repo *gitrepo.Repo, root string, i int, folder string, ignored bool) error {
	s.mu.Lock()
	synced := s.states[root].Folders[i].Status == Synced
	asked := slices.Contains(s.untrack[root], folder)
	s.mu.Unlock()
	var problem error
	if asked && synced && ignored {
		problem = repo.Untrack(ctx, folder)
	}
	n, err := repo.Tracked(ctx, folder)
	if err == nil {
		s.update(root, func(state *Project) { state.Folders[i].Tracked = n })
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
		s.update(root, func(state *Project) { state.Status = Idle })
		return // it didn't get to the end
	}
	var status Status
	s.update(root, func(state *Project) {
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
	if !slices.Contains(s.queue, root) {
		delete(s.untrack, root)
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
