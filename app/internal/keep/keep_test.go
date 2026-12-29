package keep

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFolders(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, folder := range []string{"plan", "a/b/c", "skipped/x", "build/x", "module/x", ".git/refs/tags"} {
		if err := os.MkdirAll(filepath.Join(root, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("module/.git", "gitdir: elsewhere")
	write("theirs/"+Name, "")
	write("theirs/file.txt", "x")
	write("logs/"+Name, strings.ReplaceAll(Text, "\n", "\r\n")) // as git may check it out
	write("logs/today.log", "x")
	rules := Rules{
		Skip: func(folder string) bool { return folder == "skipped" },
		Ignored: func(paths []string) (map[string]bool, error) {
			out := map[string]bool{}
			for _, p := range paths {
				out[p] = p == "build/" || strings.HasSuffix(p, ".log")
			}
			return out, nil
		},
	}
	expect := func(want ...string) {
		t.Helper()
		for range 2 { // the second time there is nothing left to do
			if err := Folders(root, rules); err != nil {
				t.Fatal(err)
			}
			var got []string
			_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, _ error) error {
				if d.Name() == Name {
					rel, _ := filepath.Rel(root, filepath.Dir(path))
					got = append(got, filepath.ToSlash(rel))
				}
				return nil
			})
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	}
	expect("a/b/c", "logs", "plan", "theirs")
	write("plan/notes.txt", "x")
	if err := os.Mkdir(filepath.Join(root, "a/b/c/d"), 0o755); err != nil {
		t.Fatal(err)
	}
	expect("a/b/c/d", "logs", "theirs")
}
