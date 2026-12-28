package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// CloneProject clones the repository at address into a new folder in parent,
// adds it as a project and returns its folder. That is "" if it was cancelled,
// or if it is a copy of a project on this PC, which the window then asks about.
func (a *App) CloneProject(address, parent string) (string, error) {
	name, err := gitrepo.CloneName(address)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(parent); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", errors.New(parent + " isn't a folder")
	}
	if outer, err := project.FindRoot(parent); err == nil {
		return "", fmt.Errorf("that folder is in the project %s; choose one outside it", outer)
	} else if !errors.Is(err, project.ErrNotProject) {
		return "", err
	}

	ctx, cancel := context.WithCancel(a.work)
	defer cancel()
	a.mu.Lock()
	if a.cancelClone != nil {
		a.mu.Unlock()
		return "", errors.New("another project is being cloned")
	}
	a.cancelClone = cancel
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.cancelClone = nil
		a.mu.Unlock()
	}()

	dir := filepath.Join(parent, name)
	if err := gitrepo.Clone(ctx, address, dir); err != nil {
		if ctx.Err() != nil {
			return "", nil
		}
		return "", err
	}
	root, err := a.AddProject(dir)
	if err == nil {
		return root, nil
	}
	if other := a.syncer.CopyOf(dir); other != "" {
		a.ask(RequestCopied, dir, other)
		return "", nil
	}
	return "", fmt.Errorf("it is in %s now, but couldn't be added: %w", dir, err)
}

// CancelClone stops CloneProject, which removes what it made.
func (a *App) CancelClone() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelClone != nil {
		a.cancelClone()
	}
}
