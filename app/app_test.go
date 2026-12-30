package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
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
	a := &App{cloud: &cloud.Cloud{}, syncer: s, work: work}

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
	if v, err := a.Changes(root); err != nil || len(v.Files) != 2 { // .gitignore and project.json
		t.Errorf("changes: %+v %v", v, err)
	}

	if err := a.Route(Choice{Root: root, Path: info.Path, To: toGit}); err != nil {
		t.Fatal(err)
	}
	if v, err := a.Changes(root); err != nil || len(v.Files) != 4 {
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
	a := &App{cloud: &cloud.Cloud{}, syncer: s, work: t.Context()}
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
	want := []Subfolder{{Path: "assets", Name: "assets", HasFolders: true}, {Path: "cache", Name: "cache"}}
	if got, err := a.Subfolders(root, ""); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("subfolders: %+v %v", got, err)
	}
	if got, err := a.Subfolders(root, "assets"); err != nil || len(got) != 1 || got[0].Path != "assets/raw" {
		t.Errorf("one level down: %+v %v", got, err)
	}
	if got, err := a.Subfolders(root, "gone"); err != nil || len(got) != 0 {
		t.Errorf("a folder that is gone: %+v %v", got, err)
	}
	if _, err := a.Subfolders(root, "../.."); err == nil {
		t.Error("listed a folder outside the project")
	}
	for _, test := range []struct{ folder, dest, want string }{
		{"assets", "cloud:personal", "goes to personal when you click Sync."},
		{"cache", "nowhere", "stays on this PC only."},
		{"cache", "git", "goes to git again, with the rest of the project."},
	} {
		if got, err := a.sendTo(root, filepath.Join(root, test.folder), test.dest); err != nil || got != test.want {
			t.Errorf("%s to %s: %q %v", test.folder, test.dest, got, err)
		}
	}
	if _, err := a.sendTo(root, filepath.Join(root, "assets", "raw"), "nowhere"); err == nil {
		t.Error("a folder inside a routed one was given its own destination")
	}
	if _, err := a.sendTo(root, root, "nowhere"); err == nil {
		t.Error("the project itself was given a destination")
	}
	if _, err := a.AddProject(filepath.VolumeName(root) + `\`); err == nil {
		t.Error("a whole drive was accepted")
	}
}

// What the Split Sink Project sample of Folder Templates makes: no id yet, and
// no Drive folders. It has to work with nothing more than being added.
func TestProjectFromTemplate(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	s, err := syncer.Open(t.TempDir(), nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{cloud: &cloud.Cloud{}, syncer: s, work: t.Context()}
	root := filepath.Join(t.TempDir(), "Harbour film")
	for name, content := range map[string]string{
		".split-sink/project.json": `{
  "version": 1,
  "name": "Harbour film",
  "routes": [
    { "path": "Footage", "to": "cloud", "account": "personal" },
    { "path": "Cache", "to": "nowhere" }
  ]
}`,
		"README.md":         "# Harbour film",
		"Footage/clip.mov":  "x",
		"Cache/preview.mov": "x",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The user may well have made the repository before adding the project.
	if out, err := exec.Command("git", "-C", root, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, err := a.AddProject(filepath.Join(root, "Footage")); err != nil || got != root {
		t.Fatalf("from a folder in it: %q %v", got, err)
	}
	if list := s.Projects(); len(list) != 1 || list[0].Name != "Harbour film" || len(list[0].Folders) != 2 {
		t.Errorf("projects: %+v", list)
	}
	v, err := a.Changes(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range v.Files {
		if strings.HasPrefix(change.Path, "Footage") || strings.HasPrefix(change.Path, "Cache") {
			t.Errorf("%s is offered for git", change.Path)
		}
	}
}

func TestResult(t *testing.T) {
	for status, wantProblem := range map[syncer.Status]bool{
		syncer.Synced: false, syncer.WillRetry: false, syncer.Asking: true, syncer.Failed: true,
	} {
		if message, problem := result(syncer.Project{Status: status}); message == "" || problem != wantProblem {
			t.Errorf("%s: %q %v", status, message, problem)
		}
	}
}

func TestAddFromTemplate(t *testing.T) {
	a := newTestApp(t)
	dir, parent := filepath.Join(t.TempDir(), "{name}"), t.TempDir()
	for file, text := range map[string]string{
		".ft/template.json":        `{"name":"Film","parameters":[{"name":"name","prompt":"Name","replaceInFileNames":true}]}`,
		".split-sink/project.json": `{"version":1,"routes":[{"path":"assets","to":"cloud","account":"theirs"},{"path":"cache","to":"nowhere"}]}`,
		"assets/first.txt":         "first",
	} {
		path := filepath.Join(dir, filepath.FromSlash(file))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if form, err := a.Template(parent); form != nil || err != nil {
		t.Errorf("a plain folder: %+v %v", form, err)
	}
	if form, err := a.Template(dir); err != nil || form.Name != "Film" {
		t.Errorf("%+v %v", form, err)
	}
	answers := map[string]string{"name": "ferry"}
	want := filepath.Join(parent, "ferry")
	plan, err := a.PlanTemplate(dir, parent, answers)
	if err != nil || plan.Exists || plan.Project != want || !reflect.DeepEqual(plan.Missing, []string{"theirs"}) {
		t.Errorf("%+v %v", plan, err)
	}
	root, err := a.AddFromTemplate(dir, parent, answers, map[string]string{"theirs": "mine"})
	if err != nil || root != want {
		t.Fatal(root, err)
	}
	p, err := project.Load(root)
	if err != nil || len(p.Routes) != 2 || p.Routes[0].Account != "mine" || p.Routes[1].To != project.Nowhere {
		t.Errorf("%+v %v", p, err)
	}
	if list := a.syncer.Projects(); len(list) != 1 || list[0].Root != want {
		t.Errorf("%+v", list)
	}
	if plan, err := a.PlanTemplate(dir, parent, answers); err != nil || !plan.Exists {
		t.Errorf("again: %+v %v", plan, err)
	}
}
