package project

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeProject(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, folderName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file(root), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func read(t *testing.T, root string) string {
	t.Helper()
	raw, err := os.ReadFile(file(root))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func free(string, string) (bool, error) { return false, nil }

// The example in the spec, plus keys this app doesn't know.
const example = `{
  "$comment": "R&D <video>",
  "version": 1,
  "id": "0b0f6c1e-6a53-4c0e-9f0e-2f4f3a1c7d10",
  "name": "video-001",
  "routes": [
    {
      "path": "assets",
      "to": "cloud",
      "colour": "red",
      "account": "personal",
      "remotePath": "Split Sink/video-001/assets"
    },
    {
      "path": "cache",
      "to": "nowhere"
    }
  ],
  "later": {
    "b": 1,
    "a": [
      2
    ]
  }
}
`

func TestSavingChangesNothingItDoesntKnow(t *testing.T) {
	root := writeProject(t, example)
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root); got != example {
		t.Errorf("the file changed:\n%s", got)
	}

	if err := p.SetRoute("assets", Cloud, "work"); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(example, `"personal",
      "remotePath": "Split Sink/video-001/assets"`, `"work"`, 1)
	if got := read(t, root); got != want {
		t.Errorf("after a new account:\n%s", got)
	}
}

func TestNewerFileIsReadOnly(t *testing.T) {
	root := writeProject(t, `{"version": 2, "name": "future", "routes": {"a": "b"}}`)
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !p.ReadOnly || p.Name != "future" {
		t.Errorf("got %+v", p)
	}
	before := read(t, root)
	if err := p.Save(); !errors.Is(err, ErrReadOnly) {
		t.Errorf("save: %v", err)
	}
	if read(t, root) != before {
		t.Error("a read-only file was changed")
	}
}

func TestRefusedFiles(t *testing.T) {
	route := func(fields string) string { return `{"version":1,"routes":[{` + fields + `}]}` }
	for name, content := range map[string]string{
		"not JSON":              `{`,
		"no version":            `{"name":"x"}`,
		"above the project":     route(`"path":"../secrets","to":"nowhere"`),
		"hidden climb":          route(`"path":"a/../../b","to":"nowhere"`),
		"absolute":              route(`"path":"C:/Users","to":"nowhere"`),
		"rooted":                route(`"path":"/Users","to":"nowhere"`),
		"backslashes":           route(`"path":"a\\b","to":"nowhere"`),
		"the project itself":    route(`"path":".","to":"nowhere"`),
		"git's folder":          route(`"path":".GIT","to":"nowhere"`),
		"our folder":            route(`"path":".split-sink","to":"nowhere"`),
		"line break":            route(`"path":"a\n*","to":"nowhere"`),
		"unknown destination":   route(`"path":"a","to":"dropbox"`),
		"no account":            route(`"path":"a","to":"cloud"`),
		"email as account":      route(`"path":"a","to":"cloud","account":"me@example.com"`),
		"remote climb":          route(`"path":"a","to":"cloud","account":"x","remotePath":"../b"`),
		"remote old versions":   route(`"path":"a","to":"cloud","account":"x","remotePath":"Split Sink/_previous/x"`),
		"overlap":               `{"version":1,"routes":[{"path":"a","to":"nowhere"},{"path":"A/b","to":"nowhere"}]}`,
		"overlap, inside first": `{"version":1,"routes":[{"path":"a/b","to":"nowhere"},{"path":"a","to":"nowhere"}]}`,
		"mixed in Drive":        `{"version":1,"routes":[{"path":"a","to":"cloud","account":"x","remotePath":"r"},{"path":"b","to":"cloud","account":"x","remotePath":"r/s"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if p, err := Parse([]byte(content)); err == nil {
				t.Errorf("accepted: %+v", p.Routes)
			}
		})
	}
}

func TestSimilarNamesDontOverlap(t *testing.T) {
	p := New(`C:\x`)
	for _, folder := range []string{"assets", "assets-raw", "other/assets", ".github"} {
		if err := p.SetRoute(folder, Nowhere, ""); err != nil {
			t.Errorf("%s: %v", folder, err)
		}
	}
	if err := p.SetRoute("assets/raw", Cloud, "personal"); err == nil {
		t.Error("a folder inside a routed one was accepted")
	}
	if len(p.Routes) != 4 {
		t.Errorf("a refused route was kept: %v", p.OutsideGit())
	}
	p.RemoveRoute("Assets")
	if want := []string{".github", "assets-raw", "other/assets"}; !reflect.DeepEqual(p.OutsideGit(), want) {
		t.Errorf("got %v", p.OutsideGit())
	}
}

func TestFindRoot(t *testing.T) {
	root := writeProject(t, example)
	deep := filepath.Join(root, "assets", "raw")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, deep, filepath.Join(root, "not", "there")} {
		if got, err := FindRoot(dir); err != nil || got != root {
			t.Errorf("from %s: %q %v", dir, got, err)
		}
	}
	if _, err := FindRoot(t.TempDir()); !errors.Is(err, ErrNotProject) {
		t.Errorf("outside a project: %v", err)
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := p.Rel(deep); err != nil || rel != "assets/raw" {
		t.Errorf("Rel: %q %v", rel, err)
	}
	for _, bad := range []string{root, filepath.Dir(root), filepath.Join(root, ".git")} {
		if rel, err := p.Rel(bad); err == nil {
			t.Errorf("Rel(%s) = %q", bad, rel)
		}
	}
}

func TestCompleteATemplate(t *testing.T) {
	root := writeProject(t, `{"version":1,"name":"a/b","routes":[
		{"path":"assets/","to":"cloud","account":"personal"},
		{"path":"audio","to":"cloud","account":"work"},
		{"path":"cache","to":"nowhere"}]}`)
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	offline := errors.New("offline")
	if _, err := p.Complete(func(string, string) (bool, error) { return false, offline }, nil); !errors.Is(err, offline) || p.ID != "" {
		t.Errorf("half completed while offline: %v %+v", err, p)
	}
	taken := func(account, remote string) (bool, error) {
		return account == "work" && remote == "Split Sink/a-b/audio", nil
	}
	if changed, err := p.Complete(taken, nil); err != nil || !changed {
		t.Errorf("complete: %v %v", changed, err)
	}
	// Both folders move to the new name, so the project stays together.
	if p.ID == "" || p.Routes[0].RemotePath != "Split Sink/a-b (2)/assets" || p.Routes[1].RemotePath != "Split Sink/a-b (2)/audio" || p.Routes[2].RemotePath != "" {
		t.Errorf("got %+v", p)
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	all := func(string, string) (bool, error) { return true, nil }
	if changed, err := again.Complete(all, nil); err != nil || changed || again.ID != p.ID {
		t.Errorf("a completed project was completed again: %v %v", changed, err)
	}
}

// A Drive folder written into a template would be shared by every project made
// from it, and one in a copied project folder by both copies.
func TestProjectsDontShareDriveFolders(t *testing.T) {
	const shared = "Split Sink/shared/assets"
	used := func(_, remote string) (bool, error) { return remote == shared, nil }
	for _, test := range []struct {
		taken func(string, string) (bool, error)
		want  string
	}{{free, shared}, {used, "Split Sink/mine/assets"}} {
		p := &Project{Root: `C:\mine`, Routes: []Route{{Path: "assets", To: Cloud, Account: "personal", RemotePath: shared}}}
		if _, err := p.Complete(test.taken, nil); err != nil || p.Routes[0].RemotePath != test.want {
			t.Errorf("got %q %v, want %q", p.Routes[0].RemotePath, err, test.want)
		}
		id := p.ID
		p.Separate()
		if p.ID == id || p.ID == "" || p.Routes[0].RemotePath != "" {
			t.Errorf("a separated copy kept something: %+v", p)
		}
	}
}

func TestPreviousIsOutsideEveryRoute(t *testing.T) {
	p := &Project{Name: "../a"}
	when := time.Date(2026, 12, 28, 9, 5, 7, 0, time.UTC)
	if got, want := p.Previous(Route{Path: "assets/raw"}, when), "Split Sink/_previous/..-a/2026-12-28 09.05.07/assets/raw"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestProjectNamesThatCollideWithOurFolders(t *testing.T) {
	for _, name := range []string{PreviousFolder, "_Previous", ".."} {
		p := &Project{Root: `C:\x`, Name: name, Routes: []Route{{Path: "a", To: Cloud, Account: "personal"}}}
		if _, err := p.Complete(free, nil); err != nil {
			t.Fatal(err)
		}
		if err := checkRoutes(p.Routes); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
