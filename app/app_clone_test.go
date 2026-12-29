package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

func TestCloneProject(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	s, err := syncer.Open(t.TempDir(), nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{syncer: s, work: t.Context()}

	source := filepath.Join(t.TempDir(), "Harbour film")
	file := filepath.Join(source, ".split-sink", "project.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	const content = `{"version": 1, "id": "3f0c4a52-8f5e-4c43-9d53-0a3c0f6f2f11", "name": "Harbour film", "routes": [
  {"path": "Footage", "to": "cloud", "account": "personal", "remotePath": "Split Sink/Harbour film/Footage"}]}`
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "."}, {"-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--quiet", "-m", "one"}} {
		if out, err := exec.Command("git", append([]string{"-C", source}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}

	// An empty folder becomes the project folder.
	empty := filepath.Join(t.TempDir(), "My film")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if root, err := a.CloneProject(source, empty); err != nil || root != empty {
		t.Errorf("an empty folder: %q %v", root, err)
	}
	if err := s.Forget(empty); err != nil {
		t.Fatal(err)
	}

	// In any other, the project gets a folder of its own.
	parent := t.TempDir()
	if err := os.WriteFile(filepath.Join(parent, "other.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := a.CloneProject(source, parent)
	if err != nil || root != filepath.Join(parent, "Harbour film") {
		t.Fatalf("%q %v", root, err)
	}
	list := s.Projects()
	if len(list) != 1 || list[0].Name != "Harbour film" || len(list[0].Folders) != 1 || list[0].Status != syncer.Queued {
		t.Errorf("projects: %+v", list)
	}
	// Nothing of the clone has changed, so there is nothing to commit.
	if out, err := exec.Command("git", "-C", root, "status", "--porcelain").CombinedOutput(); err != nil || strings.Contains(string(out), "project.json") {
		t.Errorf("status: %s %v", out, err)
	}

	if _, err := a.CloneProject(source, parent); err == nil {
		t.Error("cloned over a folder that is there")
	}
	if _, err := os.Stat(filepath.Join(root, ".split-sink", "project.json")); err != nil {
		t.Errorf("the folder that was there: %v", err)
	}
	if _, err := a.CloneProject(source, root); err == nil {
		t.Error("cloned into another project")
	}
	if _, err := a.CloneProject(filepath.Join(parent, "nothing here"), parent); err == nil {
		t.Error("cloned nothing")
	}
}
