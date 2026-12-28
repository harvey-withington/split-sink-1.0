package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// toGit is the destination of a folder without a route.
const toGit project.Destination = "git"

// LargeFile is a file and its size.
type LargeFile struct {
	Path string `json:"path"` // from the project root, with forward slashes
	Size int64  `json:"size"`
}

// FolderInfo is what the window needs to ask where a folder goes.
type FolderInfo struct {
	Folder string `json:"folder"`
	// Root is the project the folder is in or, if IsProject is false, could be
	// in. Parents are the other choices for it, nearest first.
	Root      string   `json:"root"`
	IsProject bool     `json:"isProject"`
	Parents   []string `json:"parents"`
	// Path is the folder from Root; "" when it is Root itself.
	Path    string              `json:"path"`
	To      project.Destination `json:"to"`
	Account string              `json:"account"`
	// CopyOf is another project that Root is a copy of.
	CopyOf string `json:"copyOf"`

	GitMissing bool `json:"gitMissing"`
	Repo       bool `json:"repo"`
	Tracked    int  `json:"tracked"`

	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
	// Large is the files that GitHub wouldn't accept.
	Large []LargeFile `json:"large"`
}

// Inspect looks at folder. root is the project folder the user chose, or ""
// for the one it is in or, failing that, its parent.
func (a *App) Inspect(folder, root string) (FolderInfo, error) {
	info := FolderInfo{Folder: folder, Root: root, To: toGit, Large: []LargeFile{}, Parents: parents(folder)}
	if stat, err := os.Stat(folder); err != nil {
		return info, err
	} else if !stat.IsDir() {
		return info, errors.New(folder + " isn't a folder")
	}
	found, err := project.FindRoot(folder)
	switch {
	case err == nil:
		info.Root, info.IsProject = found, true
	case !errors.Is(err, project.ErrNotProject):
		return info, err
	case root == "" && len(info.Parents) == 0:
		return info, errors.New("a whole drive can't be synced; choose a folder on it")
	case root == "":
		info.Root = info.Parents[0]
	}
	if info.Root == folder {
		return info, nil
	}

	p := project.New(info.Root)
	if info.IsProject {
		if p, err = project.Load(info.Root); err != nil {
			return info, err
		}
		if p.ReadOnly {
			return info, project.ErrReadOnly
		}
		info.CopyOf = a.syncer.CopyOf(info.Root)
	}
	if info.Path, err = p.Rel(folder); err != nil {
		return info, err
	}
	for _, r := range p.Routes {
		if r.Path == info.Path {
			info.To, info.Account = r.To, r.Account
		}
	}

	repo, err := gitrepo.Open(a.work, info.Root)
	switch {
	case errors.Is(err, gitrepo.ErrGitMissing):
		info.GitMissing = true
	case errors.Is(err, gitrepo.ErrNotRepo):
	case err != nil:
		return info, err
	default:
		info.Repo = true
		if info.Tracked, err = repo.Tracked(a.work, info.Path); err != nil {
			return info, err
		}
	}
	err = info.measure(a.work)
	return info, err
}

// measure adds up the folder's files. What can't be read isn't counted; an
// upload would report it.
func (info *FolderInfo) measure(ctx context.Context) error {
	return filepath.WalkDir(info.Folder, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		stat, err := d.Info()
		if err != nil {
			return nil
		}
		info.Files++
		info.Bytes += stat.Size()
		if stat.Size() > gitrepo.GitHubLimit {
			rel, err := filepath.Rel(info.Root, path)
			if err != nil {
				return err
			}
			info.Large = append(info.Large, LargeFile{Path: filepath.ToSlash(rel), Size: stat.Size()})
		}
		return nil
	})
}

// parents lists the folders above folder, nearest first.
func parents(folder string) []string {
	out := []string{}
	for {
		parent := filepath.Dir(folder)
		if parent == folder {
			return out
		}
		out = append(out, parent)
		folder = parent
	}
}

// AddProject makes folder a project, or finds the one it is already in, and
// returns the project's folder.
func (a *App) AddProject(folder string) (string, error) {
	if len(parents(folder)) == 0 {
		return "", errors.New("a whole drive can't be a project; choose a folder on it")
	}
	root, err := project.FindRoot(folder)
	if err == nil {
		return root, a.syncer.Add(root)
	}
	if !errors.Is(err, project.ErrNotProject) {
		return "", err
	}
	return folder, a.syncer.Edit(a.work, folder, func(*project.Project) error { return nil })
}

// Subfolders lists the folders directly in root that can have a destination.
func (a *App) Subfolders(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	p, names := project.New(root), []string{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// Refuses the folders of git and of the app itself.
		if name, err := p.Rel(filepath.Join(root, entry.Name())); err == nil {
			names = append(names, name)
		}
	}
	return names, nil
}

// Choice is where the user wants a folder to go.
type Choice struct {
	Root    string              `json:"root"`
	Path    string              `json:"path"`
	To      project.Destination `json:"to"`
	Account string              `json:"account"`
	// MakeRepo makes the project a git repository.
	MakeRepo bool `json:"makeRepo"`
	// StopTracking takes the folder out of git once it is safe to.
	StopTracking bool `json:"stopTracking"`
	Sync         bool `json:"sync"`
}

// Route sends a folder somewhere, making its project if there is none yet.
func (a *App) Route(c Choice) error {
	if c.MakeRepo {
		if err := a.MakeRepo(c.Root); err != nil {
			return err
		}
	}
	err := a.syncer.Edit(a.work, c.Root, func(p *project.Project) error {
		if c.To == toGit {
			p.RemoveRoute(c.Path)
			return nil
		}
		return p.SetRoute(c.Path, c.To, c.Account)
	})
	if err != nil {
		return err
	}
	if c.StopTracking && c.To != toGit {
		a.syncer.StopTracking(c.Root, c.Path)
	} else if c.Sync {
		a.syncer.Sync(c.Root)
	}
	return nil
}

// MakeRepo makes the project folder a git repository.
func (a *App) MakeRepo(root string) error {
	_, err := gitrepo.Init(a.work, root)
	return err
}

// MoveFolder follows a routed folder that was renamed or moved to folder.
func (a *App) MoveFolder(root, path, folder string) error {
	return a.syncer.Edit(a.work, root, func(p *project.Project) error {
		rel, err := p.Rel(folder)
		if err != nil {
			return err
		}
		return p.MoveRoute(path, rel)
	})
}

// StopTracking takes a routed folder out of git after its next upload.
func (a *App) StopTracking(root, path string) { a.syncer.StopTracking(root, path) }

// Separate makes a copied project folder a project of its own.
func (a *App) Separate(root string) error {
	return a.syncer.Edit(a.work, root, func(p *project.Project) error {
		p.Separate()
		return nil
	})
}

// Sync queues the project at root.
func (a *App) Sync(root string) { a.syncer.Sync(root) }

// SyncAll queues every project.
func (a *App) SyncAll() { a.syncer.SyncAll() }

// SetPaused stops syncing or carries on.
func (a *App) SetPaused(paused bool) { a.syncer.SetPaused(paused) }

// Forget takes a project off the list, and changes none of its files.
func (a *App) Forget(root string) error {
	if err := a.syncer.Forget(root); err != nil {
		return err
	}
	a.changed()
	return nil
}

// Version lists what SaveVersion would save.
func (a *App) Version(root string) (syncer.Version, error) { return a.syncer.Version(a.work, root) }

// SaveResult is how saving a version went. When only the push failed, the
// version is still safe on this PC.
type SaveResult struct {
	NeedsIdentity bool   `json:"needsIdentity"`
	PushProblem   string `json:"pushProblem"`
}

// SaveVersion commits what goes to git, then pushes if there is a remote.
func (a *App) SaveVersion(root, note string) (SaveResult, error) {
	saved, err := a.syncer.SaveVersion(a.work, root, note)
	switch {
	case errors.Is(err, gitrepo.ErrNoIdentity):
		return SaveResult{NeedsIdentity: true}, nil
	case saved && err != nil:
		return SaveResult{PushProblem: err.Error()}, nil
	}
	return SaveResult{}, err
}
