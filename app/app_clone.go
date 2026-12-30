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

// CloneFolder is the project folder that CloneProject would make: folder itself
// if that is empty or a project with nothing in it yet, or else a new one in it,
// named after the repository. It is "" while the address or the folder is of no
// use.
func (a *App) CloneFolder(address, folder string) string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return ""
	}
	// A whole drive can't be a project, even an empty one.
	if len(entries) == 0 && len(parents(folder)) > 0 {
		return folder
	}
	if blank, _ := a.syncer.Blank(a.work, folder); blank {
		return folder
	}
	name, err := gitrepo.CloneName(address)
	if err != nil {
		return ""
	}
	return filepath.Join(folder, name)
}

// CloneProject clones the repository at address to the folder that CloneFolder
// says, adds it as a project, starts to sync it, as its cloud folders are still
// missing, and returns its folder. That is "" if it was cancelled,
// or if it is a copy of a project on this PC, which the window then asks about.
func (a *App) CloneProject(address, folder string) (string, error) {
	if _, err := gitrepo.CloneName(address); err != nil {
		return "", err
	}
	if info, err := os.Stat(folder); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", errors.New(folder + " isn't a folder")
	}
	blank, _ := a.syncer.Blank(a.work, folder)
	if outer, err := project.FindRoot(folder); err == nil && !blank {
		return "", fmt.Errorf("that folder is in the project %s; choose one outside it", outer)
	} else if err != nil && !errors.Is(err, project.ErrNotProject) {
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

	dir := a.CloneFolder(address, folder)
	if dir == "" {
		return "", errors.New("can't read the folder " + folder)
	}
	bring := func() error { return gitrepo.Clone(ctx, address, dir) }
	if blank {
		bring = func() error { return a.syncer.TakeOver(ctx, dir, address) }
	}
	if err := bring(); err != nil {
		if ctx.Err() != nil {
			return "", nil
		}
		return "", err
	}
	return a.addCloned(dir)
}

// addCloned adds the project that was just brought to dir, and syncs it.
func (a *App) addCloned(dir string) (string, error) {
	root, err := a.AddProject(dir)
	if err == nil {
		a.syncer.Sync(root, "", "")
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
