package main

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/suggest"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// suggestions wait for the user to accept or dismiss them. They last until the
// app quits: looking again is quick.
type suggestions struct {
	mu sync.Mutex
	of map[string][]suggest.Suggestion // by root
}

// put adds suggestions for a project. A newer one for a folder replaces the
// older one.
func (s *suggestions) put(root string, added []suggest.Suggestion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.of == nil {
		s.of = map[string][]suggest.Suggestion{}
	}
	kept := slices.DeleteFunc(slices.Clone(s.of[root]), func(old suggest.Suggestion) bool {
		return slices.ContainsFunc(added, func(n suggest.Suggestion) bool { return strings.EqualFold(n.Path, old.Path) })
	})
	s.of[root] = append(kept, added...)
}

// drop removes those for these folders, or all of a project's with none.
func (s *suggestions) drop(root string, paths []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.of[root] = slices.DeleteFunc(slices.Clone(s.of[root]), func(old suggest.Suggestion) bool {
		return len(paths) == 0 || slices.Contains(paths, old.Path)
	})
	if len(s.of[root]) == 0 {
		delete(s.of, root)
	}
}

// open are the ones that the projects don't answer yet.
func (s *suggestions) open(projects []syncer.Project) map[string][]suggest.Suggestion {
	s.mu.Lock()
	all := maps.Clone(s.of)
	s.mu.Unlock()
	out := map[string][]suggest.Suggestion{}
	for _, p := range projects {
		left := slices.DeleteFunc(slices.Clone(all[p.Root]), func(x suggest.Suggestion) bool {
			return slices.ContainsFunc(p.Folders, func(f syncer.Folder) bool { return project.Overlaps(f.Path, x.Path) })
		})
		if len(left) > 0 {
			out[p.Root] = left
		}
	}
	return out
}

// Suggest looks through a project for folders that could go somewhere other
// than git, and returns how many it found.
func (a *App) Suggest(root string) (int, error) {
	p, err := project.Load(root)
	if err != nil {
		return 0, err
	}
	repo, err := gitrepo.Open(a.work, root)
	if err != nil && !errors.Is(err, gitrepo.ErrNotRepo) && !errors.Is(err, gitrepo.ErrGitMissing) {
		return 0, err
	}
	found, err := suggest.Look(a.work, root, suggest.Rules{
		Large: gitrepo.GitHubLimit,
		Skip: func(folders []string) (map[string]bool, error) {
			skip := map[string]bool{}
			if repo != nil {
				ignored, err := repo.Ignored(a.work, withSlash(folders))
				if err != nil {
					return nil, err
				}
				for _, folder := range folders {
					skip[folder] = ignored[folder+"/"]
				}
			}
			for _, folder := range folders {
				for _, r := range p.Routes {
					skip[folder] = skip[folder] || strings.EqualFold(r.Path, folder)
				}
			}
			return skip, nil
		},
		Tracked: func(folder string) (int, error) {
			if repo == nil {
				return 0, nil
			}
			return repo.Tracked(a.work, folder)
		},
	})
	if err != nil {
		return 0, err
	}
	// Above a folder that has a destination there is no room for another.
	found = slices.DeleteFunc(found, func(s suggest.Suggestion) bool {
		return slices.ContainsFunc(p.Routes, func(r project.Route) bool { return project.Overlaps(r.Path, s.Path) })
	})
	if accounts := a.cloud.Accounts(); len(accounts) > 0 {
		for i := range found {
			if found[i].To == project.Cloud {
				found[i].Account = accounts[0].Name
			}
		}
	}
	a.suggestions.put(root, found)
	a.changed()
	return len(found), nil
}

// withSlash tells git that these are folders, for patterns that end in one.
func withSlash(folders []string) []string {
	out := make([]string, len(folders))
	for i, folder := range folders {
		out[i] = folder + "/"
	}
	return out
}

// Dismiss drops the suggestions for some folders, or all of a project's.
func (a *App) Dismiss(root string, paths []string) {
	a.suggestions.drop(root, paths)
	a.changed()
}

// Accept gives folders the destinations that were suggested, all or none.
func (a *App) Accept(root string, chosen []suggest.Suggestion) error {
	err := a.syncer.Edit(a.work, root, func(p *project.Project) error {
		for _, s := range chosen {
			if s.To == toGit {
				p.RemoveRoute(s.Path)
			} else if err := p.SetRoute(s.Path, s.To, s.Account); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	paths := []string{}
	for _, s := range chosen {
		paths = append(paths, s.Path)
	}
	if len(paths) > 0 {
		a.Dismiss(root, paths)
	}
	return nil
}
