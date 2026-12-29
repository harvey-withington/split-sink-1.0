package syncer

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/keep"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

func TestFolderChanges(t *testing.T) {
	t.Parallel()
	s := start(t, &fakeCloud{})
	root := filepath.Join(t.TempDir(), "plain")
	write(t, filepath.Join(root, "notes", "a.txt"), "x")
	git(t, root, "init", "--quiet")
	if err := s.Edit(t.Context(), root, func(p *project.Project) error { return p.SetRoute("cache", project.Nowhere, "") }); err != nil {
		t.Fatal(err)
	}
	s.syncNow(t, root)
	mkdir := func(folder string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(name string) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(when string, want ...string) {
		t.Helper()
		c, err := s.Changes(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, change := range c.Files {
			line := string(change.Kind) + " " + change.Path
			if change.Folder {
				line += "/"
			}
			got = append(got, line)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", when, got, want)
		}
	}
	expect("after a sync")
	mkdir("plan/ideas")
	mkdir("cache/x") // goes nowhere
	expect("a new folder", "added plan/ideas/")
	if _, err := os.Stat(filepath.Join(root, "plan", "ideas", keep.Name)); err == nil {
		t.Error("looking at the changes made a file")
	}
	s.syncNow(t, root)
	expect("synced")
	remove("plan/ideas/" + keep.Name)
	expect("only the hidden file is gone")
	remove("plan/ideas")
	expect("a folder is gone", "deleted plan/ideas/")
	mkdir("plan/later")
	remove("notes/a.txt")
	expect("renamed, and another emptied", "deleted notes/a.txt", "deleted plan/ideas/", "added plan/later/")
	s.syncNow(t, root)
	write(t, filepath.Join(root, "plan", "later", "b.txt"), "x")
	expect("a file in a known folder", "added plan/later/b.txt")
	s.syncNow(t, root)
	expect("in the end")
}
