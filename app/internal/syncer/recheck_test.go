package syncer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// only is the one problem of the project at root, or "".
func only(t *testing.T, s *Syncer, root string) Problem {
	t.Helper()
	s.Recheck(root)
	got := s.project(root)
	if len(got.Problems) == 0 {
		return Problem{}
	}
	if len(got.Problems) > 1 || got.Status != Failed {
		t.Errorf("one problem was expected: %+v", got)
	}
	return got.Problems[0]
}

func TestAMovedProjectIsFound(t *testing.T) {
	t.Parallel()
	s := start(t, &fakeCloud{})
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	s.syncNow(t, root)
	if got := only(t, s, root); got.Code != "" {
		t.Fatalf("a project in its place: %+v", got)
	}

	// Into a folder of its own, so that the old place still exists.
	moved, away := filepath.Join(root, "video-1.0"), root+"-moving"
	if err := errors.Join(os.Rename(root, away), os.Mkdir(root, 0o755), os.Rename(away, moved)); err != nil {
		t.Fatal(err)
	}
	if got := only(t, s, root); got.Code != ProjectMoved || got.Detail != moved {
		t.Errorf("moved inside: %+v", got)
	}
	s.add(t, moved)
	if s.Knows(root) || s.project(moved).LastSync.IsZero() {
		t.Error("the new place didn't take over from the old one")
	}

	beside := root + "-renamed"
	if err := os.Rename(moved, beside); err != nil {
		t.Fatal(err)
	}
	if got := only(t, s, moved); got.Code != ProjectMissing && got.Code != ProjectGone {
		t.Errorf("too far away to be found: %+v", got)
	}
}

func TestADecoupledProjectIsRepairedOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	s := start(t, &fakeCloud{})
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	s.syncNow(t, root)
	before, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, ".split-sink")); err != nil {
		t.Fatal(err)
	}
	if got := only(t, s, root); got.Code != ProjectMissing {
		t.Errorf("decoupled: %+v", got)
	}
	// Nothing else makes it a project again by the way.
	err = s.Edit(context.Background(), root, func(p *project.Project) error { return p.SetRoute("cache", project.Nowhere, "") })
	if !errors.Is(err, project.ErrNotProject) {
		t.Errorf("a destination was set in a decoupled project: %v", err)
	}
	if got := s.syncNow(t, root); got.Problems[0].Code != ProjectMissing {
		t.Errorf("synced: %+v", got)
	}

	if err := s.Repair(root); err != nil {
		t.Fatal(err)
	}
	after, err := project.Load(root)
	if err != nil || after.ID != before.ID || len(after.Routes) != 1 || after.Routes[0].RemotePath != before.Routes[0].RemotePath {
		t.Errorf("repaired: %+v %v", after, err)
	}
	if got := s.project(root); got.gone() || len(got.Folders) != 1 {
		t.Errorf("after the repair: %+v", got)
	}
	if got := s.syncNow(t, root); got.Status != Synced {
		t.Errorf("the next sync: %+v", got)
	}

	if err := os.Rename(root, filepath.Join(t.TempDir(), "elsewhere")); err != nil {
		t.Fatal(err)
	}
	if got := only(t, s, root); got.Code != ProjectGone {
		t.Errorf("the whole folder is gone: %+v", got)
	}
	if err := s.Repair(root); err == nil {
		t.Error("made a folder for a project that is gone")
	}
}
