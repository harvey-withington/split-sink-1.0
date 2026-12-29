package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// A folder that was made a project too soon can still become the one online.
func TestBlankProjectBecomesTheOneOnline(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	s, err := syncer.Open(t.TempDir(), nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{syncer: s, work: t.Context()}
	git := func(root string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(root, name, text string) {
		t.Helper()
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	newProject := func(name string, inGit, saved bool) string {
		t.Helper()
		root := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := a.AddProject(root); err != nil {
			t.Fatal(err)
		}
		if inGit {
			if err := a.MakeRepo(root); err != nil {
				t.Fatal(err)
			}
		}
		if saved {
			git(root, "add", ".")
			git(root, "commit", "--quiet", "-m", "one")
		}
		return root
	}

	const id = "3f0c4a52-8f5e-4c43-9d53-0a3c0f6f2f11"
	online := t.TempDir()
	git(online, "init", "--quiet", "--initial-branch=trunk")
	write(online, "notes.txt", "hello")
	write(online, ".split-sink/project.json", `{"version": 1, "id": "`+id+`", "name": "Harbour film", "routes": []}`)
	git(online, "add", ".")
	git(online, "commit", "--quiet", "-m", "theirs")

	arrived := func(what, root string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if raw, err := os.ReadFile(filepath.Join(root, "notes.txt")); err != nil || string(raw) != "hello" {
			t.Errorf("%s: notes.txt: %q %v", what, raw, err)
		}
		if raw, _ := os.ReadFile(filepath.Join(root, ".split-sink", "project.json")); !strings.Contains(string(raw), id) {
			t.Errorf("%s: project.json: %s", what, raw)
		}
		if got := git(root, "status", "--porcelain", "--branch"); got != "## trunk...origin/trunk" {
			t.Errorf("%s: status: %q", what, got)
		}
		if err := s.Forget(root); err != nil {
			t.Fatal(err)
		}
		// Or the next one is a copy of it.
		if err := os.RemoveAll(filepath.Join(root, ".split-sink")); err != nil {
			t.Fatal(err)
		}
	}
	for what, state := range map[string][2]bool{"no repository": {}, "nothing saved": {true}, "synced": {true, true}} {
		root := newProject("video", state[0], state[1])
		if got := a.CloneFolder(online, root); got != root {
			t.Errorf("%s: would go to %q", what, got)
		}
		_, err := a.CloneProject(online, root)
		arrived("cloned, "+what, root, err)
	}
	root := newProject("video", true, true)
	arrived("connected", root, a.ConnectOnline(root, online))

	// One with something in it, now or before, is left alone.
	full := newProject("full", true, false)
	write(full, "mine.txt", "mine")
	git(full, "add", ".")
	git(full, "commit", "--quiet", "-m", "mine")
	refused := func(what string) {
		t.Helper()
		head := git(full, "rev-parse", "HEAD")
		if err := a.ConnectOnline(full, online); err == nil {
			t.Errorf("%s: connected", what)
		}
		if _, err := a.CloneProject(online, full); err == nil {
			t.Errorf("%s: cloned", what)
		}
		if git(full, "rev-parse", "HEAD") != head || git(full, "remote") != "" {
			t.Errorf("%s: changed", what)
		}
	}
	refused("with a file")
	git(full, "rm", "--quiet", "mine.txt")
	git(full, "commit", "--quiet", "-m", "gone")
	refused("with a file in its history")

	// A bad address leaves a blank one as it was.
	root = newProject("video", true, true)
	if _, err := a.CloneProject(filepath.Join(online, "nothing"), root); err == nil || git(root, "remote") != "" {
		t.Errorf("a bad address: %v", err)
	}
	if blank, err := s.Blank(t.Context(), root); !blank || err != nil {
		t.Errorf("no longer blank: %v", err)
	}
}

func TestProblemsForTheLog(t *testing.T) {
	got := problemsOf(syncer.Project{
		Problems: []syncer.Problem{{Code: syncer.Other, Detail: "can't open https://ann:secret@example.com/film.git"}},
		Folders:  []syncer.Folder{{Path: "a"}, {Path: "b", Problem: &syncer.Problem{Code: syncer.Offline, Detail: "no network"}}},
	})
	if len(got) != 2 || got[0] != "other: can't open https://example.com/film.git" || got[1] != "b offline: no network" {
		t.Errorf("got %q", got)
	}
}
