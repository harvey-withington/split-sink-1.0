package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

func TestInspectAndRoute(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	work, cancel := context.WithCancel(t.Context())
	defer cancel()
	s, err := syncer.Open(t.TempDir(), nil, func() {}) // never run, so nothing is uploaded
	if err != nil {
		t.Fatal(err)
	}
	a := &App{syncer: s, work: work}

	root := filepath.Join(t.TempDir(), "video")
	assets := filepath.Join(root, "media", "assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "small.txt"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	big, err := os.Create(filepath.Join(assets, "big.bin"))
	if err != nil {
		t.Fatal(err)
	}
	err = big.Truncate(gitrepo.GitHubLimit + 1)
	big.Close()
	if err != nil {
		t.Fatal(err)
	}

	info, err := a.Inspect(assets, "")
	if err != nil || info.IsProject || info.Root != filepath.Dir(assets) || info.Path != "assets" || info.Parents[1] != root {
		t.Errorf("a plain folder: %+v %v", info, err)
	}
	info, err = a.Inspect(assets, root)
	if err != nil || info.Path != "media/assets" || info.To != toGit || info.Repo {
		t.Errorf("with another root: %+v %v", info, err)
	}
	if info.Files != 2 || info.Bytes != gitrepo.GitHubLimit+6 || len(info.Large) != 1 || info.Large[0].Path != "media/assets/big.bin" {
		t.Errorf("sizes: %+v", info)
	}

	if err := a.Route(Choice{Root: root, Path: info.Path, To: project.Nowhere, MakeRepo: true}); err != nil {
		t.Fatal(err)
	}
	// The project is found now, whatever root is suggested.
	info, err = a.Inspect(assets, filepath.Dir(assets))
	if err != nil || !info.IsProject || info.Root != root || info.To != project.Nowhere || !info.Repo {
		t.Errorf("once routed: %+v %v", info, err)
	}
	if v, err := a.Version(root); err != nil || len(v.Changes) != 2 { // .gitignore and project.json
		t.Errorf("version: %+v %v", v, err)
	}

	if err := a.Route(Choice{Root: root, Path: info.Path, To: toGit}); err != nil {
		t.Fatal(err)
	}
	if v, err := a.Version(root); err != nil || len(v.Changes) != 4 {
		t.Errorf("back in git: %+v %v", v, err)
	}
	if info, err := a.Inspect(root, ""); err != nil || info.Path != "" || !info.IsProject {
		t.Errorf("the project itself: %+v %v", info, err)
	}
	if _, err := a.Inspect(filepath.VolumeName(root)+`\`, ""); err == nil {
		t.Error("a whole drive was accepted")
	}
}

func TestAddProject(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	s, err := syncer.Open(t.TempDir(), nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{syncer: s, work: t.Context()}
	root := filepath.Join(t.TempDir(), "video")
	for _, name := range []string{"assets/raw", ".git", "cache"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The second time, from a folder inside it, finds the same project.
	for _, folder := range []string{root, filepath.Join(root, "assets", "raw")} {
		if got, err := a.AddProject(folder); err != nil || got != root {
			t.Errorf("%s: %q %v", folder, got, err)
		}
	}
	if list := s.Projects(); len(list) != 1 || list[0].Name != "video" {
		t.Errorf("projects: %+v", list)
	}
	if got, err := a.Subfolders(root); err != nil || !reflect.DeepEqual(got, []string{"assets", "cache"}) {
		t.Errorf("subfolders: %q %v", got, err)
	}
	if _, err := a.AddProject(filepath.VolumeName(root) + `\`); err == nil {
		t.Error("a whole drive was accepted")
	}
}
