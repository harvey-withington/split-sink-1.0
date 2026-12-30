package template

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		found[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

const descriptor = `{"name":"Film","description":"A film","parameters":[
	{"name":"projectName","type":"text","prompt":"Name","placeholder":"such as harbour","replaceInFileNames":true,"replaceInFiles":true},
	{"name":"version","type":"text","prompt":"Version","defaultValue":"1.0","replaceInFileNames":true},
	{"name":"account","type":"text","prompt":"Account","defaultValue":"personal","replaceInFiles":true},
	{"name":"","match":"^_Template - ","replaceInFileNames":true}]}`

// film is a template as they are made for films: a folder for all versions, with
// the first in it. The template folder is a synced project itself.
func film(t *testing.T) (dir, parent string) {
	t.Helper()
	parent = t.TempDir()
	dir = filepath.Join(parent, "_Template - {projectName}")
	inner := filepath.Join(dir, "{projectName}-{version}")
	write(t, filepath.Join(dir, ".ft", "template.json"), descriptor)
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main")
	write(t, filepath.Join(dir, ".split-sink", "project.json"), `{"version":1,"id":"the-template","name":"t","routes":[]}`)
	write(t, filepath.Join(dir, ".split-sink", "local", "memory"), "x")
	write(t, filepath.Join(inner, "README.md.ft$"), "# {{$projectName}}")
	write(t, filepath.Join(inner, ".split-sink", "project.json.ft$"), `{"version":1,"routes":[{"path":"assets","to":"cloud","account":"{{$account}}"},{"path":"cache","to":"nowhere"}]}`)
	return dir, parent
}

func open(t *testing.T, dir string) *Template {
	t.Helper()
	got, err := Open(dir)
	if err != nil || got == nil {
		t.Fatal(got, err)
	}
	return got
}

func TestFilm(t *testing.T) {
	dir, parent := film(t)
	tpl := open(t, dir)
	form := tpl.Form()
	want := []Question{
		{Name: "projectName", Label: "Name", Placeholder: "such as harbour", Required: true},
		{Name: "version", Label: "Version", Default: "1.0", Required: true},
		{Name: "account", Label: "Account", Default: "personal"},
	}
	if form.Parent != parent || form.Name != "Film" || !reflect.DeepEqual(form.Questions, want) {
		t.Errorf("%+v", form)
	}

	answers := map[string]string{"projectName": "ferry", "account": "work"}
	plan, err := tpl.Plan(parent, answers)
	outer := filepath.Join(parent, "ferry")
	if err != nil || !reflect.DeepEqual(plan, Plan{Folder: outer, Project: filepath.Join(outer, "ferry-1.0"), Files: 2, Accounts: []string{"work"}}) {
		t.Errorf("%+v %v", plan, err)
	}
	if _, err := os.Stat(outer); err == nil {
		t.Error("a plan made something")
	}
	if _, err := tpl.Make(t.Context(), parent, answers); err != nil {
		t.Fatal(err)
	}
	got := files(t, outer)
	if len(got) != 2 || got["ferry-1.0/README.md"] != "# ferry" || !strings.Contains(got["ferry-1.0/.split-sink/project.json"], `"account":"work"`) {
		t.Errorf("made: %v", got)
	}

	// The same again would replace it. Another version goes beside it.
	if _, err := tpl.Make(t.Context(), parent, answers); !errors.Is(err, ErrExists) {
		t.Errorf("twice: %v", err)
	}
	write(t, filepath.Join(outer, "ferry-1.0", "README.md"), "mine")
	answers["version"] = "2.0"
	if _, err := tpl.Make(t.Context(), parent, answers); err != nil {
		t.Fatal(err)
	}
	if got := files(t, outer); len(got) != 4 || got["ferry-1.0/README.md"] != "mine" || got["ferry-2.0/README.md"] != "# ferry" {
		t.Errorf("a second version: %v", got)
	}
	left, _ := filepath.Glob(filepath.Join(parent, ".split-sink-new-*"))
	if len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestWhichFolderIsTheProject(t *testing.T) {
	for name, test := range map[string]struct {
		files []string
		want  string
	}{
		"plain":            {[]string{"a.txt", "sub/b.txt"}, "x"},
		"one folder":       {[]string{"x-1/a.txt"}, "x/x-1"},
		"folder and file":  {[]string{"x-1/a.txt", "a.txt"}, "x"},
		"with its project": {[]string{"x-1/.split-sink/project.json", "a.txt"}, "x/x-1"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, parent := filepath.Join(t.TempDir(), "x"), t.TempDir()
			write(t, filepath.Join(dir, ".ft", "template.json"), `{"name":"x"}`)
			for _, file := range test.files {
				write(t, filepath.Join(dir, filepath.FromSlash(file)), `{"version":1}`)
			}
			plan, err := open(t, dir).Make(t.Context(), parent, nil)
			if err != nil || plan.Project != filepath.Join(parent, filepath.FromSlash(test.want)) {
				t.Errorf("%+v %v", plan, err)
			}
			if _, err := os.Stat(plan.Project); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	dir, parent := film(t)
	tpl := open(t, dir)
	if _, err := tpl.Plan(parent, nil); err == nil {
		t.Error("a project without a name")
	}
	if _, err := tpl.Plan(dir, map[string]string{"projectName": "a"}); err == nil {
		t.Error("in the template itself")
	}
	inside := filepath.Join(parent, "other")
	write(t, filepath.Join(inside, ".split-sink", "project.json"), `{"version":1}`)
	if _, err := tpl.Plan(inside, map[string]string{"projectName": "a"}); err == nil {
		t.Error("in another project")
	}
	if got, err := Open(parent); got != nil || err != nil {
		t.Errorf("a plain folder: %v %v", got, err)
	}
	write(t, filepath.Join(parent, ".ft", "template.json"), "{")
	if _, err := Open(parent); err == nil {
		t.Error("a damaged template")
	}
}
