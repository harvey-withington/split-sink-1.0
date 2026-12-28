package syncer

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// namePatience is how long saving a version waits for Drive.
const namePatience = 20 * time.Second

// Add makes the project at root one that this PC knows.
func (s *Syncer) Add(root string) error {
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
	p, err := project.Load(root)
	if errors.Is(err, project.ErrNotProject) {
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
	_, err = openRepo(ctx, p)
	return err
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
			s.update(listed.Root, func(state *Project) {
				state.Status, state.Problems = Failed, []Problem{*problemOf(err)}
			})
			continue
		}
		p.Root = listed.Root
		s.showFolders(p)
	}
}

// showFolders lists p's folders, keeping what is known of those that haven't
// changed.
func (s *Syncer) showFolders(p *project.Project) {
	s.update(s.listed(p.Root), func(state *Project) {
		folders := foldersOf(p, Idle)
		for i, f := range folders {
			old := slices.IndexFunc(state.Folders, func(o Folder) bool {
				return o.Path == f.Path && o.To == f.To && o.Account == f.Account
			})
			if old >= 0 {
				folders[i] = state.Folders[old]
				folders[i].InDrive = f.InDrive
			}
		}
		state.Folders = folders
		if state.Status == "" {
			state.Status = Idle
		}
	})
}

// listed is the one spelling of root that is used as a key.
func (s *Syncer) listed(root string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := indexOf(s.known, root); i >= 0 {
		return s.known[i].Root
	}
	return root
}

// Version is what saving a version would do.
type Version struct {
	GitMissing bool             `json:"gitMissing"`
	Repo       bool             `json:"repo"`
	Remote     bool             `json:"remote"`
	Changes    []gitrepo.Change `json:"changes"`
}

// Version lists the changes since the last version of the project at root.
func (s *Syncer) Version(ctx context.Context, root string) (Version, error) {
	s.files.Lock()
	defer s.files.Unlock()
	v := Version{Changes: []gitrepo.Change{}}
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
	if v.Remote, err = repo.HasRemote(ctx); err != nil {
		return v, err
	}
	v.Changes, err = repo.Changes(ctx)
	return v, err
}

// SaveVersion commits everything that goes to git, then pushes if there is
// somewhere to push to. If only the push failed, saved is still true.
//
// unnamed means that Drive couldn't be asked, so the version doesn't say where
// some folders are, and another PC couldn't download them.
func (s *Syncer) SaveVersion(ctx context.Context, root, note string) (saved, unnamed bool, err error) {
	unnamed = !s.nameFolders(ctx, root)
	repo, err := s.commit(ctx, root, note)
	if err != nil {
		return false, false, err
	}
	return true, unnamed, push(ctx, repo)
}

// nameFolders gives the cloud folders that have never been synced their place
// in Drive, for the project file to go into a version with. It reports whether
// they all have one.
func (s *Syncer) nameFolders(ctx context.Context, root string) bool {
	p, err := project.Load(root)
	if err != nil || p.ReadOnly || !slices.ContainsFunc(p.Routes, func(r project.Route) bool { return unnamed(p, r) }) {
		return true // or commit has something to say about it
	}
	ctx, cancel := context.WithTimeout(ctx, namePatience)
	defer cancel()
	if p, err = s.prepare(ctx, root); err != nil {
		return false
	}
	for _, r := range p.Routes {
		s.updateFolder(root, r.Path, func(f *Folder) { f.InDrive = r.RemotePath != "" })
	}
	return true
}

// unnamed reports whether a cloud folder has yet to get its place in Drive. One
// that isn't on this PC doesn't: another PC may have given it one.
func unnamed(p *project.Project, r project.Route) bool {
	return r.To == project.Cloud && r.RemotePath == "" && !missing(folderOf(p.Root, r))
}

func (s *Syncer) commit(ctx context.Context, root, note string) (*gitrepo.Repo, error) {
	s.files.Lock()
	defer s.files.Unlock()
	p, err := project.Load(root)
	if err != nil {
		return nil, err
	}
	if p.ReadOnly {
		return nil, project.ErrReadOnly
	}
	repo, err := gitrepo.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	// First, or a folder that belongs in the cloud could end up in git.
	if err := repo.Ignore(ctx, p.OutsideGit()); err != nil {
		return nil, err
	}
	return repo, repo.Save(ctx, note)
}
