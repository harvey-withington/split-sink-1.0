package syncer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// ErrNoCopy means the app never read the project file that is gone.
var ErrNoCopy = errors.New("Split Sink has no copy of this project's settings; remove it from the list and add it again")

// gone reports whether the project isn't where it should be.
func (p Project) gone() bool {
	return slices.ContainsFunc(p.Problems, func(problem Problem) bool {
		return problem.Code == ProjectMissing || problem.Code == ProjectGone || problem.Code == ProjectMoved
	})
}

// Knows reports whether the project at root is on the list.
func (s *Syncer) Knows(root string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return indexOf(s.known, root) >= 0
}

// problemAt is problemOf for the project at root, and says more if it is gone.
func (s *Syncer) problemAt(root string, err error) *Problem {
	problem := problemOf(err)
	if problem.Code != ProjectMissing {
		return problem
	}
	if now := s.movedTo(root); now != "" {
		return &Problem{Code: ProjectMoved, Detail: now}
	}
	if missing(root) {
		problem.Code = ProjectGone
	}
	return problem
}

// movedTo looks for the project that was at root where people tend to put it:
// in a folder inside that one, or beside it under another name.
func (s *Syncer) movedTo(root string) string {
	s.mu.Lock()
	id := ""
	if i := indexOf(s.known, root); i >= 0 {
		id = s.known[i].ID
	}
	s.mu.Unlock()
	if id == "" {
		return ""
	}
	for _, parent := range []string{root, filepath.Dir(root)} {
		entries, _ := os.ReadDir(parent) // one that can't be read has nothing to offer
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			folder := filepath.Join(parent, entry.Name())
			if p, err := project.Load(folder); err == nil && p.ID == id && !sameRoot(folder, root) {
				return folder
			}
		}
	}
	return ""
}

// Recheck notices that the project at root was moved or decoupled, or is back,
// without a sync.
func (s *Syncer) Recheck(root string) {
	root = s.Listed(root)
	s.mu.Lock()
	skip := indexOf(s.known, root) < 0 || s.running == root || slices.Contains(s.queue, root)
	s.mu.Unlock()
	if skip {
		return
	}
	p, err := project.Load(root)
	before := s.project(root)
	switch {
	case errors.Is(err, project.ErrNotProject):
		problem := *s.problemAt(root, err)
		if !slices.Equal(before.Problems, []Problem{problem}) {
			s.update(root, func(state *Project) { state.Status, state.Problems = Failed, []Problem{problem} })
		}
	case err == nil && before.gone():
		s.update(root, func(state *Project) { state.Status, state.Problems = Idle, nil })
		s.showFolders(p)
	}
}

// Repair puts the project file back at root as it last was. What the project
// remembered of earlier syncs is gone, so the next one deletes nothing and asks
// about files that differ.
func (s *Syncer) Repair(root string) error {
	root = s.Listed(root)
	s.mu.Lock()
	text := ""
	if i := indexOf(s.known, root); i >= 0 {
		text = s.known[i].Copy
	}
	s.mu.Unlock()
	if text == "" {
		return ErrNoCopy
	}
	s.files.Lock()
	err := project.Restore(root, text)
	s.files.Unlock()
	if err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	s.Recheck(root)
	return nil
}
