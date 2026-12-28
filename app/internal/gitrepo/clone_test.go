package gitrepo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCloneName(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/ann/film.git": "film",
		" https://github.com/ann/film/ ":  "film",
		"git@github.com:ann/film.git":     "film",
		"server:film":                     "film",
		`D:\repos\Harbour film`:           "Harbour film",
		`D:\repos\film\.git`:              "film",
		"":                                "",
		"https://github.com/ann/..":       "",
		"https://github.com/ann/CON":      "",
		"https://github.com/ann/film?x=1": "",
	} {
		got, err := CloneName(address)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%q: %q %v", address, got, err)
		}
	}
}

func TestClone(t *testing.T) {
	source := newRepo(t)
	source.write(t, "notes.txt", "x")
	source.save(t)
	parent := t.TempDir()

	dir := filepath.Join(parent, "copy")
	if err := Clone(t.Context(), source.root, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Error(err)
	}
	if err := Clone(t.Context(), source.root, dir); err == nil {
		t.Error("cloned over a folder that is there")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Errorf("the folder that was there: %v", err)
	}

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for name, clone := range map[string]func(dir string) error{
		"cancelled":     func(dir string) error { return Clone(cancelled, source.root, dir) },
		"no repository": func(dir string) error { return Clone(t.Context(), filepath.Join(parent, "nope"), dir) },
		"an option":     func(dir string) error { return Clone(t.Context(), "--upload-pack=calc", dir) },
	} {
		left := filepath.Join(parent, name)
		if err := clone(left); err == nil {
			t.Errorf("%s: worked", name)
		}
		if _, err := os.Stat(left); !os.IsNotExist(err) {
			t.Errorf("%s: something was left: %v", name, err)
		}
		// An empty folder that was there stays, and stays empty.
		if err := os.Mkdir(left, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := clone(left); err == nil {
			t.Errorf("%s: worked in an empty folder", name)
		}
		if entries, err := os.ReadDir(left); err != nil || len(entries) != 0 {
			t.Errorf("%s: the empty folder: %v %v", name, entries, err)
		}
	}
}
