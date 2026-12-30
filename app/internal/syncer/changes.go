package syncer

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/keep"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// Change is a file, or an empty folder, that differs from the last sync.
type Change struct {
	gitrepo.Change
	Folder bool `json:"folder"`
}

// Changes is what the next sync would save in git.
type Changes struct {
	GitMissing bool `json:"gitMissing"`
	Repo       bool `json:"repo"`
	// Online is the address of the online copy, or "". OnThisPC means that it is
	// only another folder here.
	Online   string   `json:"online"`
	OnThisPC bool     `json:"onThisPC"`
	Files    []Change `json:"files"`
}

// Changes lists the files and empty folders at root that have changed since they were last saved
// in git.
func (s *Syncer) Changes(ctx context.Context, root string) (Changes, error) {
	s.files.Lock()
	defer s.files.Unlock()
	v := Changes{Files: []Change{}}
	if _, err := project.Load(root); errors.Is(err, project.ErrNotProject) {
		return v, nil // Recheck tells the user
	}
	repo, err := gitrepo.Open(ctx, root)
	switch {
	case errors.Is(err, gitrepo.ErrGitMissing):
		v.GitMissing = true
		return v, nil
	case errors.Is(err, gitrepo.ErrNotRepo):
		return v, nil
	case err != nil:
		return v, err
	}
	v.Repo = true
	// As commit does, or a project from a template or a pull would list folders
	// that don't go to git. One that can't be read or changed is only listed.
	if p, err := project.Load(root); err == nil && !p.ReadOnly {
		if err := repo.Ignore(ctx, p.OutsideGit()); err != nil {
			return v, err
		}
	}
	if v.Online, v.OnThisPC, err = repo.Online(ctx); err != nil {
		return v, err
	}
	files, err := repo.Changes(ctx)
	if err != nil {
		return v, err
	}
	empty, err := keep.Empty(root, keepRules(ctx, repo))
	if err != nil {
		return v, err
	}
	v.Files = withFolders(root, files, empty)
	return v, nil
}

// withFolders lists the changes in git and the folders that are new and empty.
// Git only knows such a folder by the file that keep puts in it at the next
// sync, so that file is shown as the folder it stands for.
func withFolders(root string, files []gitrepo.Change, empty []string) []Change {
	changes := []Change{}
	known := map[string]bool{} // folders that something was deleted from, so not new
	for _, file := range files {
		folder := path.Dir(file.Path)
		if file.Kind == gitrepo.Deleted {
			for up := folder; up != "."; up = path.Dir(up) {
				known[up] = true
			}
		}
		if path.Base(file.Path) == keep.Name && folder != "." {
			if file.Kind == gitrepo.Deleted && slices.Contains(empty, folder) {
				continue // the next sync puts it back
			}
			if standsForFolder(filepath.Join(root, filepath.FromSlash(folder)), file.Kind) {
				changes = append(changes, folderChange(folder, file.Kind))
				continue
			}
		}
		changes = append(changes, Change{Change: file})
	}
	for _, folder := range empty {
		if !known[folder] {
			changes = append(changes, folderChange(folder, gitrepo.Added))
		}
	}
	slices.SortStableFunc(changes, func(x, y Change) int { return strings.Compare(x.Path, y.Path) })
	return changes
}

func folderChange(folder string, kind gitrepo.ChangeKind) Change {
	return Change{Change: gitrepo.Change{Path: folder, Kind: kind}, Folder: true}
}

// standsForFolder reports whether a change to the keep file in folder is really
// one to the folder: it is new with nothing else in it, or gone.
func standsForFolder(folder string, kind gitrepo.ChangeKind) bool {
	entries, err := os.ReadDir(folder)
	switch kind {
	case gitrepo.Added:
		return err == nil && len(entries) == 1
	case gitrepo.Deleted:
		return errors.Is(err, os.ErrNotExist)
	}
	return false
}
