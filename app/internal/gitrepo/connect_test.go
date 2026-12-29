package gitrepo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnect(t *testing.T) {
	t.Parallel()
	r, other := newRepo(t), newRepo(t)
	online := t.TempDir()
	r.must(t, "init", "--quiet", "--bare", online)
	for repo, name := range map[*Repo]string{r: "a.txt", other: "b.txt"} {
		repo.write(t, name, name)
		repo.save(t)
	}
	if err := r.Connect(t.Context(), filepath.Join(online, "nothing")); err == nil {
		t.Error("connected to nothing")
	}
	if err := r.Connect(t.Context(), online); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	if address, local, err := r.Online(t.Context()); err != nil || address != online || !local {
		t.Errorf("online: %q %v %v", address, local, err)
	}

	// Another one takes its place, but not if there is something wrong with it.
	if err := r.Connect(t.Context(), filepath.Join(online, "nothing")); err == nil || r.must(t, "remote", "get-url", "origin") != online {
		t.Errorf("a bad address lost the good one: %v", err)
	}
	next := t.TempDir()
	r.must(t, "init", "--quiet", "--bare", next)
	if err := r.Connect(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	if err := r.Fetch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	branch := r.must(t, "symbolic-ref", "--short", "HEAD")
	if got := r.must(t, "ls-remote", next, "refs/heads/"+branch); !strings.HasPrefix(got, r.must(t, "rev-parse", "HEAD")) {
		t.Errorf("the new one has %q", got)
	}
	r.must(t, "remote", "set-url", "origin", "https://ann:secret@example.com/film.git")
	if address, local, err := r.Online(t.Context()); err != nil || address != "https://example.com/film.git" || local {
		t.Errorf("online: %q %v %v", address, local, err)
	}
	if err := other.Connect(t.Context(), online); !errors.Is(err, ErrOtherContent) {
		t.Errorf("another project's: %v", err)
	}
	if other.must(t, "remote") != "" {
		t.Error("connected all the same")
	}
	if err := newRepo(t).Connect(t.Context(), online); !errors.Is(err, ErrOtherContent) {
		t.Errorf("no versions here: %v", err)
	}
	// The same project again, such as after its connection was removed.
	r.must(t, "remote", "remove", "origin")
	if err := r.Connect(t.Context(), online); err != nil {
		t.Errorf("its own: %v", err)
	}

	sub := filepath.Join(other.root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	inside, err := Open(t.Context(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if err := inside.Connect(t.Context(), online); !errors.Is(err, ErrPartOfBigger) {
		t.Errorf("part of a bigger one: %v", err)
	}
}
