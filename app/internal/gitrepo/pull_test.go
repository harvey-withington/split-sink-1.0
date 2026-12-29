package gitrepo

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
)

// twoPCs share an online copy that has a.txt, b.txt and c.txt.
func twoPCs(t *testing.T) (one, two *Repo) {
	t.Helper()
	one = newRepo(t)
	online := t.TempDir()
	one.must(t, "init", "--quiet", "--bare", online)
	one.must(t, "remote", "add", "origin", online)
	for _, name := range []string{"a.txt", "b.txt", "été [1].txt"} {
		one.write(t, name, "first\n")
	}
	one.save(t)
	if err := one.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "two")
	if err := Clone(t.Context(), online, dir); err != nil {
		t.Fatal(err)
	}
	two, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return one, two
}

func (r *Repo) read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.root, name))
	if errors.Is(err, os.ErrNotExist) {
		return "(none)"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (r *Repo) pull(t *testing.T, choices map[string]conflict.Choice) []conflict.File {
	t.Helper()
	if err := r.Fetch(t.Context()); err != nil {
		t.Fatal(err)
	}
	conflicts, err := r.Merge(t.Context(), choices)
	if err != nil {
		t.Fatal(err)
	}
	return conflicts
}

func TestMergeOfDifferentFiles(t *testing.T) {
	t.Parallel()
	one, two := twoPCs(t)
	one.write(t, "a.txt", "one\n")
	one.save(t)
	if err := one.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	two.write(t, "b.txt", "two\n")
	two.save(t)
	if got := two.pull(t, nil); len(got) != 0 {
		t.Errorf("conflicts: %+v", got)
	}
	if err := two.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	one.pull(t, nil)
	for _, r := range []*Repo{one, two} {
		if a, b := r.read(t, "a.txt"), r.read(t, "b.txt"); a != "one\n" || b != "two\n" || len(r.changes(t)) != 0 {
			t.Errorf("%q %q %v", a, b, r.changes(t))
		}
	}
	one.pull(t, nil) // nothing new
}

func TestMergeConflicts(t *testing.T) {
	t.Parallel()
	one, two := twoPCs(t)
	const odd = "été [1].txt"
	for r, text := range map[*Repo]string{one: "one\n", two: "two, longer\n"} {
		r.write(t, "a.txt", text)
		r.write(t, odd, text)
	}
	if err := os.Remove(filepath.Join(two.root, "b.txt")); err != nil {
		t.Fatal(err)
	}
	one.write(t, "b.txt", "one\n")
	one.save(t)
	two.save(t)
	if err := one.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	head := two.must(t, "rev-parse", "HEAD")
	got := two.pull(t, map[string]conflict.Choice{"a.txt": conflict.Here})
	names := []string{}
	for _, file := range got {
		names = append(names, file.Path)
		if file.Path == odd && (file.Here.Size != 12 || file.There.Size != 4 || file.Here.Time.IsZero() || file.There.Time.IsZero()) {
			t.Errorf("sides: %+v", file)
		}
		if file.Path == "b.txt" && file.Here.Size != 0 {
			t.Errorf("deleted here: %+v", file)
		}
	}
	slices.Sort(names)
	if !reflect.DeepEqual(names, []string{"b.txt", odd}) {
		t.Errorf("conflicts: %q", names)
	}
	if two.must(t, "rev-parse", "HEAD") != head || two.read(t, "a.txt") != "two, longer\n" || len(two.changes(t)) != 0 {
		t.Error("something was merged while there are questions")
	}

	if got := two.pull(t, map[string]conflict.Choice{"a.txt": conflict.There, "b.txt": conflict.Here, odd: conflict.Both}); len(got) != 0 {
		t.Fatalf("still conflicts: %+v", got)
	}
	for name, want := range map[string]string{"a.txt": "one\n", "b.txt": "(none)", odd: "two, longer\n", "été [1] (from Git).txt": "one\n"} {
		if got := two.read(t, name); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if len(two.changes(t)) != 0 {
		t.Errorf("not all of it was saved: %v", two.changes(t))
	}
	if err := two.Push(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestMergeThatCantStart(t *testing.T) {
	t.Parallel()
	one, two := twoPCs(t)
	one.write(t, "new.txt", "one\n")
	one.save(t)
	if err := one.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	two.write(t, "new.txt", "not saved\n")
	if err := two.Fetch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := two.Merge(t.Context(), nil); err == nil || two.read(t, "new.txt") != "not saved\n" {
		t.Errorf("a file that isn't in git: %v, %q", err, two.read(t, "new.txt"))
	}
	alone := newRepo(t)
	alone.write(t, "a.txt", "a")
	alone.save(t)
	alone.pull(t, nil) // nowhere to pull from
}

func TestSaveLeavesOutWhatGitHubRefuses(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(t, "notes.txt", "x")
	r.write(t, "big [1].mov", "")
	if err := os.Truncate(filepath.Join(r.root, "big [1].mov"), GitHubLimit+1); err != nil {
		t.Fatal(err)
	}
	for _, want := range []error{nil, ErrNothingToSave} {
		if tooLarge, err := r.Save(t.Context(), ""); !errors.Is(err, want) || !slices.Equal(tooLarge, []string{"big [1].mov"}) {
			t.Errorf("%q %v", tooLarge, err)
		}
	}
	if got := r.must(t, "log", "-1", "--format=%s", "--name-only"); got != "Sync notes.txt\n\nnotes.txt" {
		t.Errorf("saved: %q", got)
	}
}
