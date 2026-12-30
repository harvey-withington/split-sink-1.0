package syncer

import (
	"context"
	"slices"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// sync brings one project up to date everywhere: git first, as it is quick and
// may bring news about the folders, then those in the cloud. Trouble with one
// doesn't stop the others.
func (s *Syncer) sync(ctx context.Context, root string) {
	by := s.askedOf(root).by
	s.update(root, func(state *Project) { *state = starting(*state, by) })
	fail := func(err error) {
		if err != nil && ctx.Err() == nil {
			problem := *s.problemAt(root, err)
			s.update(root, func(state *Project) { state.Problems = append(state.Problems, problem) })
		}
	}
	defer s.conclude(ctx, root)

	// Named before the version is saved, for other PCs to find the folders.
	if _, _, _, err := s.prepare(ctx, root); err != nil {
		fail(err)
		return
	}
	inGit, err := s.syncGit(ctx, root)
	fail(err)
	// Once more, as the project may have changed with what was pulled.
	p, renamed, unnamed, err := s.prepare(ctx, root)
	if err != nil {
		fail(err)
		return
	}
	s.showStarted(p)
	for _, r := range p.Routes {
		if r.To == project.Cloud && ctx.Err() == nil {
			s.syncFolder(ctx, p, r, unnamed)
		}
	}
	if !inGit || ctx.Err() != nil {
		return
	}
	untracked, err := s.untrack(ctx, root)
	fail(err)
	if (untracked || renamed) && ctx.Err() == nil {
		_, err := s.syncGit(ctx, root)
		fail(err)
	}
}

// starting is what to show until the project has been read and git and Drive
// have answered, which takes seconds: the same folders, with the first of them
// looking for changes.
func starting(state Project, by string) Project {
	first := true
	for i, f := range state.Folders {
		next := newFolder(f.Path, f.To, f.Account)
		next.Status, next.Tracked = f.Status, f.Tracked
		if f.To == project.Cloud {
			next.Status = Queued
			if first {
				next.Status, first = Syncing, false
			}
		}
		state.Folders[i] = next
	}
	return Project{Folders: state.Folders, Git: state.Git, StartedBy: by}
}

// showStarted lists the folders p has now.
func (s *Syncer) showStarted(p *project.Project) {
	s.update(s.Listed(p.Root), func(state *Project) {
		before := state.Folders
		state.Folders = foldersOf(p, Synced)
		for i, f := range state.Folders {
			if old := slices.IndexFunc(before, func(o Folder) bool { return o.Path == f.Path }); old >= 0 {
				state.Folders[i].Tracked = before[old].Tracked // until it is counted again
			}
		}
	})
}

// settle gives the folders that a sync didn't get to another status.
func settle(state *Project, status Status) {
	for i, f := range state.Folders {
		if f.Status == Syncing || f.Status == Queued {
			state.Folders[i].Status = status
		}
	}
}

// prepare loads a project and settles where its cloud folders go. named says
// that this was new for some. If Drive couldn't be asked, unnamed says why, and
// everything else can go on.
func (s *Syncer) prepare(ctx context.Context, root string) (p *project.Project, named bool, unnamed, err error) {
	s.choosing.Lock()
	defer s.choosing.Unlock()
	if err := s.free(root); err != nil {
		return nil, false, nil, err
	}
	for {
		p, err := project.Load(root)
		if err != nil {
			return nil, false, nil, err
		}
		if p.ReadOnly {
			return nil, false, nil, project.ErrReadOnly
		}
		// Before Complete, as a copied folder mustn't choose or make anything.
		if err := s.identify(p); err != nil {
			return nil, false, nil, err
		}
		changed, err := p.Complete(func(account, remotePath string) (bool, error) {
			return s.cloud.Exists(ctx, account, remotePath)
		}, func(r project.Route) bool { return missing(folderOf(p.Root, r)) })
		if err != nil {
			return p, named, err, nil
		}
		if !changed {
			return p, named, nil, nil
		}
		// Made now and not by the first upload, so that no other project can
		// choose the same ones in between.
		for _, r := range p.Routes {
			if r.To == project.Cloud && r.RemotePath != "" {
				if err := s.cloud.MakeFolder(ctx, r.Account, r.RemotePath); err != nil {
					p, loadErr := project.Load(root) // without the names
					return p, named, err, loadErr
				}
			}
		}
		if err := s.keep(p); err != nil {
			return nil, false, nil, err
		}
		named = true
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
		state.Status = outcome(*state)
		status = state.Status
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	// A request that couldn't be met isn't kept: the user would no longer
	// expect it. One made since belongs to the sync that is queued.
	if a, found := s.asked[root]; found && !slices.Contains(s.queue, root) {
		a.untrack, a.answers = nil, nil
		s.asked[root] = a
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

// outcome is the worst that happened to any part of a project.
func outcome(state Project) Status {
	any := func(status Status) bool {
		return slices.ContainsFunc(state.Folders, func(f Folder) bool { return f.Status == status })
	}
	switch {
	case len(state.Problems) > 0 || len(state.TooLarge) > 0 || any(Failed):
		return Failed
	case len(state.Conflicts) > 0 || any(Asking):
		return Asking
	case any(WillRetry):
		return WillRetry
	}
	return Synced
}
