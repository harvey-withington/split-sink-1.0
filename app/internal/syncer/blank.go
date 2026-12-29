package syncer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// ErrNotBlank means that a project has something in it that TakeOver would lose.
var ErrNotBlank = errors.New("the project isn't empty")

// Blank reports whether the project at root has nothing in it yet but what
// Split Sink made itself, so that another can take its place.
func (s *Syncer) Blank(ctx context.Context, root string) (bool, error) {
	s.files.Lock()
	defer s.files.Unlock()
	return blank(ctx, root)
}

func blank(ctx context.Context, root string) (bool, error) {
	if !holdsOnly(root, ".split-sink", ".gitignore", ".git") || !holdsOnly(filepath.Join(root, ".split-sink"), "project.json", "local") {
		return false, nil
	}
	p, err := project.Load(root)
	if err != nil || p.ReadOnly || len(p.Routes) > 0 {
		return false, err
	}
	ignore, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil && !errors.Is(err, os.ErrNotExist) || strings.TrimSpace(string(ignore)) != "" {
		return false, err
	}
	repo, err := gitrepo.Open(ctx, root)
	if errors.Is(err, gitrepo.ErrNotRepo) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return repo.OnlyHolds(ctx, ".split-sink/project.json", ".gitignore")
}

func holdsOnly(folder string, names ...string) bool {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		known := false
		for _, name := range names {
			known = known || strings.EqualFold(entry.Name(), name)
		}
		if !known {
			return false
		}
	}
	return true
}

// TakeOver replaces the blank project at root by the one in the repository at
// address. It has to be added again after that, as its id is another.
func (s *Syncer) TakeOver(ctx context.Context, root, address string) error {
	s.files.Lock()
	defer s.files.Unlock()
	if ok, err := blank(ctx, root); err != nil {
		return err
	} else if !ok {
		return ErrNotBlank
	}
	repo, err := gitrepo.Open(ctx, root)
	if errors.Is(err, gitrepo.ErrNotRepo) {
		repo, err = gitrepo.Init(ctx, root)
	}
	if err != nil {
		return err
	}
	if err := repo.CanConnect(); err != nil {
		return err
	}
	return repo.TakeOver(ctx, address)
}
