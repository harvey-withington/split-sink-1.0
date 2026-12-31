package e2e

import (
	"os"
	"strings"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// A project on two PCs, in git and on a server, through what happens to one: a
// change on each side, one on both, a deletion and a folder that goes.
func TestTwoPCs(t *testing.T) {
	w := newWorld(t, "webdav")
	one := w.newPC("one")
	one.makeProject()
	one.write("script.md", []byte("one"))
	one.write("footage/a.mov", []byte("a"))
	one.write("footage/b.mov", []byte("b"))
	one.mustSync()
	two := w.newPC("two")
	two.must("add", map[string]any{"folder": two.root})
	two.mustSync()
	text := func(p *pc, name string) string {
		content, err := os.ReadFile(p.file(name))
		if err != nil {
			return "-"
		}
		return string(content)
	}
	both := func(name, want string) {
		t.Helper()
		if a, b := text(one, name), text(two, name); a != want || b != want {
			t.Errorf("%s: %q here and %q there, not %q", name, a, b, want)
		}
	}
	both("script.md", "one")
	both("footage/a.mov", "a")

	one.write("script.md", []byte("one, longer"))
	two.write("footage/a.mov", []byte("a from two"))
	two.write("footage/new.mov", []byte("new"))
	two.mustSync()
	one.mustSync()
	two.mustSync()
	both("script.md", "one, longer")
	both("footage/a.mov", "a from two")
	both("footage/new.mov", "new")

	// The same files on both: neither may win by itself.
	one.write("script.md", []byte("script by one"))
	one.write("footage/a.mov", []byte("footage by one"))
	two.write("script.md", []byte("script by number two"))
	two.write("footage/a.mov", []byte("footage by number two"))
	one.mustSync()
	after, err := two.sync()
	if err != nil || after.Status != syncer.Asking || len(after.Conflicts) != 1 || len(after.Folders) != 1 || len(after.Folders[0].Conflicts) != 1 {
		t.Fatalf("%v %s", err, show(after))
	}
	if text(two, "script.md") != "script by number two" || text(two, "footage/a.mov") != "footage by number two" || text(one, "footage/a.mov") != "footage by one" {
		t.Error("a conflict changed a file before it was settled")
	}
	two.must("resolve", map[string]any{"root": two.root, "path": "", "paths": []string{"script.md"}, "keep": conflict.Here})
	two.must("resolve", map[string]any{"root": two.root, "path": "footage", "paths": []string{"a.mov"}, "keep": conflict.Both})
	two.mustSync()
	one.mustSync()
	both("script.md", "script by number two")
	both("footage/a.mov", "footage by number two")
	copies := 0
	for name, content := range files(t, one.file("footage")) {
		if strings.HasPrefix(name, "a (from ") && string(content) == "footage by one" {
			copies++
		}
	}
	if copies != 1 {
		t.Errorf("keeping both left %d copies of the other one", copies)
	}

	if err := os.Remove(one.file("footage/b.mov")); err != nil {
		t.Fatal(err)
	}
	one.mustSync()
	two.mustSync()
	both("footage/b.mov", "-")

	// Everything gone is a question, and the answer can be to bring it back.
	before := files(t, one.file("footage"))
	if err := os.RemoveAll(two.file("footage")); err != nil {
		t.Fatal(err)
	}
	if after, err := two.sync(); err != nil || after.Folders[0].Problem == nil || after.Folders[0].Problem.Code != syncer.FolderMissing {
		t.Fatalf("%v %s", err, show(after))
	}
	one.mustSync()
	expect(t, "one", one.file("footage"), before)
	two.must("settle", map[string]any{"root": two.root, "path": "footage", "answer": syncer.Restore})
	two.mustSync()
	expect(t, "two", two.file("footage"), before)
}
