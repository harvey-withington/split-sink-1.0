package syncer

import (
	"context"
	"errors"
	"slices"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// download fetches the files this PC lacks. It changes neither the project
// file nor git, so a project that has just been cloned stays as it came.
func (s *Syncer) download(ctx context.Context, j job) {
	s.update(j.root, func(state *Project) { state.Problems = nil })
	p, err := project.Load(j.root)
	if err == nil && p.ReadOnly {
		err = project.ErrReadOnly
	}
	if err == nil {
		err = s.identify(p)
	}
	if err != nil {
		s.update(j.root, func(state *Project) { state.Problems = []Problem{*problemOf(err)} })
	} else {
		s.showFolders(p)
		wanted := slices.DeleteFunc(slices.Clone(p.Routes), func(r project.Route) bool {
			return r.To != project.Cloud || j.folder != "" && j.folder != r.Path
		})
		for _, r := range wanted {
			s.updateFolder(j.root, r.Path, func(f *Folder) {
				*f = newFolder(f.Path, f.To, f.Account, f.InDrive)
				f.Status = Queued
			})
		}
		for _, r := range wanted {
			if ctx.Err() == nil {
				s.fetch(ctx, j.root, r)
			}
		}
	}
	s.update(j.root, func(state *Project) {
		switch {
		case ctx.Err() != nil:
			state.Status = Idle
			settle(state, Queued)
		case len(state.Problems) > 0 || slices.ContainsFunc(state.Folders, func(f Folder) bool { return f.Status == Failed }):
			state.Status = Failed
		default:
			state.Status = Downloaded
		}
	})
}

// fetch downloads what is missing from the cloud folder of route r.
func (s *Syncer) fetch(ctx context.Context, root string, r project.Route) {
	set := func(change func(*Folder)) { s.updateFolder(root, r.Path, change) }
	if r.RemotePath == "" {
		set(func(f *Folder) { f.Status, f.Problem = Failed, problemOf(errNoDriveFolder) })
		return
	}
	set(func(f *Folder) { f.Status = Downloading })
	var differs []string
	err := s.repeat(ctx, func() (err error) {
		job := cloud.Copy{Account: r.Account, Folder: folderOf(root, r), RemotePath: r.RemotePath}
		differs, err = s.cloud.Download(ctx, job, func(progress cloud.Progress) {
			set(func(f *Folder) { f.Progress = progress })
		})
		return err
	})
	set(func(f *Folder) {
		f.Differs = append(f.Differs, differs...)
		switch {
		case ctx.Err() != nil:
			f.Status = Queued
		case errors.Is(err, cloud.ErrNotInDrive):
			f.Status, f.Problem = Failed, &Problem{Code: NotInDrive, Detail: r.Account}
		case err != nil:
			f.Status, f.Problem = Failed, problemOf(err)
		default:
			f.Status = Downloaded
		}
	})
}
