package syncer

import (
	"maps"
	"slices"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
)

// Answer is what to do about a folder whose files are all gone on one side.
type Answer string

const (
	// Restore brings the files back from the other side.
	Restore Answer = "restore"
	// Delete deletes them on the other side too.
	Delete Answer = "delete"
)

// asked is what the user wants of a project's next sync.
type asked struct {
	note    string   // for the version
	by      string   // the program that asked for it, or "" for the user
	untrack []string // folders to take out of git
	// choices settle conflicts, by folder ("" is git) and then by path from
	// that folder. They are kept until their conflict is gone.
	choices map[string]map[string]conflict.Choice
	answers map[string]Answer // by folder
}

func (a asked) clone() asked {
	choices := make(map[string]map[string]conflict.Choice, len(a.choices))
	for folder, of := range a.choices {
		choices[folder] = maps.Clone(of)
	}
	return asked{note: a.note, by: a.by, untrack: slices.Clone(a.untrack), choices: choices, answers: maps.Clone(a.answers)}
}

func (s *Syncer) askedOf(root string) asked {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[root].clone()
}

// ask changes what is asked of the project at root, which must be the listed
// spelling.
func (s *Syncer) ask(root string, change func(*asked)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.asked[root].clone()
	if a.answers == nil {
		a.answers = map[string]Answer{}
	}
	change(&a)
	s.asked[root] = a
}

// Sync queues a project that Add has accepted. note goes on its version, and
// may be "". by names the program that asks, and is "" for the user. One that is already waiting isn't queued twice; one that is
// running syncs again afterwards.
func (s *Syncer) Sync(root, note, by string) {
	root = s.Listed(root)
	s.ask(root, func(a *asked) {
		a.by = by
		if note != "" {
			a.note = note
		}
	})
	s.enqueue(root)
}

// StopTracking queues a sync that also takes a folder that is kept on this PC
// only out of git. Those that go to the cloud leave git by themselves.
func (s *Syncer) StopTracking(root, folder string) {
	root = s.Listed(root)
	s.ask(root, func(a *asked) {
		if !slices.Contains(a.untrack, folder) {
			a.untrack = append(a.untrack, folder)
		}
	})
	s.enqueue(root)
}

// Choose settles conflicts in a folder, or in git with "", and syncs.
func (s *Syncer) Choose(root, folder string, paths []string, choice conflict.Choice) {
	root = s.Listed(root)
	s.ask(root, func(a *asked) {
		if a.choices[folder] == nil {
			a.choices[folder] = map[string]conflict.Choice{}
		}
		for _, path := range paths {
			a.choices[folder][path] = choice
		}
	})
	s.update(root, func(state *Project) {
		answered := func(f conflict.File) bool { return slices.Contains(paths, f.Path) }
		if folder == "" {
			state.Conflicts = slices.DeleteFunc(slices.Clone(state.Conflicts), answered)
		}
		for i, f := range state.Folders {
			if f.Path == folder {
				state.Folders[i].Conflicts = slices.DeleteFunc(slices.Clone(f.Conflicts), answered)
			}
		}
	})
	s.enqueue(root)
}

// Settle says what to do about a folder whose files are gone, and syncs.
func (s *Syncer) Settle(root, folder string, answer Answer) {
	root = s.Listed(root)
	s.ask(root, func(a *asked) { a.answers[folder] = answer })
	s.enqueue(root)
}

// unanswered are the conflicts to show: one may have been settled while the
// sync that found it was running.
func (s *Syncer) unanswered(root, folder string, found []conflict.File) []conflict.File {
	choices := s.askedOf(root).choices[folder]
	return slices.DeleteFunc(append([]conflict.File{}, found...), func(f conflict.File) bool { return choices[f.Path] != "" })
}

// used drops the choices a sync began with, except for those paths where they
// are still needed. Newer ones are for the next sync.
func (s *Syncer) used(root, folder string, choices map[string]conflict.Choice, needed []string) {
	s.ask(root, func(a *asked) {
		for path, choice := range choices {
			if a.choices[folder][path] == choice && !slices.Contains(needed, path) {
				delete(a.choices[folder], path)
			}
		}
	})
}
