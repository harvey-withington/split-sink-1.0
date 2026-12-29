package syncer

import (
	"context"
	"errors"
	"slices"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/keep"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// pushTries is how often to pull again when somebody else pushed meanwhile.
const pushTries = 3

// syncGit saves a version of what goes to git, brings in the versions of the
// online copy, and pushes. It reports whether git is in order: not if there is
// no repository, or conflicts are left.
func (s *Syncer) syncGit(ctx context.Context, root string) (done bool, err error) {
	for try := 1; ; try++ {
		done, err = s.exchange(ctx, root)
		if !errors.Is(err, gitrepo.ErrBehind) || try == pushTries {
			return done, err
		}
	}
}

func (s *Syncer) exchange(ctx context.Context, root string) (bool, error) {
	repo, err := s.commit(ctx, root)
	if err != nil || repo == nil {
		return false, err
	}
	online, err := repo.HasRemote(ctx)
	if err != nil {
		return false, err
	}
	if !online {
		s.update(root, func(state *Project) { state.Git = GitLocal })
		return true, nil
	}
	s.update(root, func(state *Project) { state.Git = GitOnline })
	if err := repo.Fetch(ctx); err != nil {
		return false, err
	}
	if merged, err := s.merge(ctx, repo, root); err != nil || !merged {
		return false, err
	}
	err = repo.Push(ctx)
	return err == nil, err
}

// commit saves a version if anything has changed. The repository is nil if the
// project has none or git isn't installed: the cloud works without.
func (s *Syncer) commit(ctx context.Context, root string) (*gitrepo.Repo, error) {
	note := s.askedOf(root).note
	s.files.Lock()
	defer s.files.Unlock()
	p, err := project.Load(root)
	if err != nil {
		return nil, err
	}
	repo, err := gitrepo.Open(ctx, root)
	switch {
	case errors.Is(err, gitrepo.ErrNotRepo):
		s.update(root, func(state *Project) { state.Git = GitNone })
		return nil, nil
	case errors.Is(err, gitrepo.ErrGitMissing):
		s.update(root, func(state *Project) { state.Git = GitMissing })
		return nil, nil
	case err != nil:
		return nil, err
	}
	// First, or a folder that belongs in the cloud could end up in git.
	if err := repo.Ignore(ctx, p.OutsideGit()); err != nil {
		return nil, err
	}
	// Those in routed folders are for syncFolder.
	if err := keep.Folders(root, keepRules(ctx, repo)); err != nil {
		return nil, err
	}
	tooLarge, err := repo.Save(ctx, note)
	s.update(root, func(state *Project) { state.TooLarge = append([]string{}, tooLarge...) })
	if err != nil && !errors.Is(err, gitrepo.ErrNothingToSave) {
		return nil, err
	}
	s.ask(root, func(a *asked) {
		if a.note == note {
			a.note = ""
		}
	})
	return repo, nil
}

// merge reports whether what was fetched is in the project now.
func (s *Syncer) merge(ctx context.Context, repo *gitrepo.Repo, root string) (bool, error) {
	choices := s.askedOf(root).choices[""]
	s.files.Lock()
	defer s.files.Unlock()
	p, err := project.Load(root)
	if err != nil {
		return false, err
	}
	tracked := map[string]int{}
	for _, r := range p.Routes {
		if tracked[r.Path], err = repo.Tracked(ctx, r.Path); err != nil {
			return false, err
		}
	}
	conflicts, err := repo.Merge(ctx, choices)
	if err != nil {
		return false, err
	}
	if len(conflicts) > 0 {
		found := s.unanswered(root, "", conflicts)
		s.update(root, func(state *Project) { state.Conflicts = found })
		return false, nil
	}
	s.used(root, "", choices, nil)
	// Another PC took a folder out of git once it was in the cloud, and with
	// that git deleted it here. The user didn't, so it is to come back.
	for _, r := range p.Routes {
		if r.To != project.Cloud || r.RemotePath == "" || tracked[r.Path] == 0 {
			continue
		}
		left, err := repo.Tracked(ctx, r.Path)
		if err != nil {
			return false, err
		}
		if left == 0 {
			if err := cloud.Forget(p.Private(), r.Account, r.RemotePath); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

// untrack takes the folders out of git that are safely in the cloud, and those
// the user asked for. The next version tells the other PCs. It counts what is
// still in git, and reports whether anything changed.
func (s *Syncer) untrack(ctx context.Context, root string) (changed bool, err error) {
	wanted := s.askedOf(root).untrack
	s.files.Lock()
	defer s.files.Unlock()
	p, err := project.Load(root)
	if err != nil {
		return false, err
	}
	repo, err := gitrepo.Open(ctx, root)
	if err != nil {
		return false, err
	}
	// Unless git ignores a folder, the next version would only put it back.
	if err := repo.Ignore(ctx, p.OutsideGit()); err != nil {
		return false, err
	}
	synced := map[string]bool{}
	for _, f := range s.project(root).Folders {
		synced[f.Path] = f.Status == Synced
	}
	var errs []error
	for _, r := range p.Routes {
		n, err := repo.Tracked(ctx, r.Path)
		if err == nil && n > 0 && (r.To == project.Cloud && synced[r.Path] || r.To == project.Nowhere && slices.Contains(wanted, r.Path)) {
			if err = repo.Untrack(ctx, r.Path); err == nil {
				n, changed = 0, true
			}
		}
		if err != nil {
			errs = append(errs, err)
		}
		s.updateFolder(root, r.Path, func(f *Folder) { f.Tracked = n })
	}
	return changed, errors.Join(errs...)
}

// keepRules leave out what doesn't go to git.
func keepRules(ctx context.Context, repo *gitrepo.Repo) keep.Rules {
	return keep.Rules{
		Skip:    func(folder string) bool { return folder == ".split-sink" },
		Ignored: func(paths []string) (map[string]bool, error) { return repo.Ignored(ctx, paths) },
	}
}
