package syncer

import (
	"context"
	"errors"
	"slices"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// Add makes the project at root one that this PC knows.
func (s *Syncer) Add(root string) error {
	if err := s.free(root); err != nil {
		return err
	}
	p, err := project.Load(root)
	if err != nil {
		return err
	}
	if err := s.identify(p); err != nil {
		return err
	}
	s.showFolders(p)
	return nil
}

// Edit changes the project at root, or a new one if there is none yet, and
// brings .gitignore in line. A sync that is running carries on as it began.
func (s *Syncer) Edit(ctx context.Context, root string, change func(*project.Project) error) error {
	s.files.Lock()
	defer s.files.Unlock()
	if err := s.free(root); err != nil {
		return err
	}
	p, err := project.Load(root)
	if errors.Is(err, project.ErrNotProject) && !s.Knows(root) { // or it is for the user to repair
		p, err = project.New(root), nil
	}
	if err != nil {
		return err
	}
	if p.ReadOnly {
		return project.ErrReadOnly
	}
	if err := change(p); err != nil {
		return err
	}
	if other := s.copyOf(p); other != "" {
		return errCopied{other}
	}
	if err := p.Save(); err != nil {
		return err
	}
	if err := s.identify(p); err != nil {
		return err
	}
	s.showFolders(p)
	repo, err := gitrepo.Open(ctx, root)
	if errors.Is(err, gitrepo.ErrNotRepo) || errors.Is(err, gitrepo.ErrGitMissing) {
		return nil
	}
	if err != nil {
		return err
	}
	return repo.Ignore(ctx, p.OutsideGit())
}

// CopyOf is the folder that the project at root was copied from, if this PC
// knows it, or "".
func (s *Syncer) CopyOf(root string) string {
	p, err := project.Load(root)
	if err != nil {
		return ""
	}
	return s.copyOf(p)
}

func (s *Syncer) copyOf(p *project.Project) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := identify(s.known, p)
	var copied errCopied
	if errors.As(err, &copied) {
		return copied.other
	}
	return ""
}

// readAll shows the folders of every known project before its first sync.
func (s *Syncer) readAll() {
	for _, listed := range s.Projects() {
		p, err := project.Load(listed.Root)
		if err != nil {
			problem := *s.problemAt(listed.Root, err)
			s.update(listed.Root, func(state *Project) {
				state.Status, state.Problems = Failed, []Problem{problem}
			})
			continue
		}
		p.Root = listed.Root
		s.showFolders(p)
		if p.ID != "" {
			_ = s.identify(p) // for its copy of the project file; the next sync reports trouble
		}
	}
}

// showFolders lists p's folders, keeping what is known of those that haven't
// changed.
func (s *Syncer) showFolders(p *project.Project) {
	s.update(s.Listed(p.Root), func(state *Project) {
		folders := foldersOf(p, Idle)
		for i, f := range folders {
			old := slices.IndexFunc(state.Folders, func(o Folder) bool {
				return o.Path == f.Path && o.To == f.To && o.Account == f.Account
			})
			if old >= 0 {
				folders[i] = state.Folders[old]
			}
		}
		state.Folders = folders
		if state.Status == "" {
			state.Status = Idle
		}
	})
}

// Listed is the one spelling of root that is used as a key.
func (s *Syncer) Listed(root string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := indexOf(s.known, root); i >= 0 {
		return s.known[i].Root
	}
	return root
}
