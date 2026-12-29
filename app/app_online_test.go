package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// Makes a private repository on the developer's own GitHub account, which has
// to be deleted by hand.
func TestLiveGitHub(t *testing.T) {
	name := os.Getenv("SPLITSINK_LIVE_GITHUB")
	if name == "" {
		t.Skip("set SPLITSINK_LIVE_GITHUB to a name for a new repository")
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	s, err := syncer.Open(t.TempDir(), nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan syncer.Project, 1)
	s.Finished = func(p syncer.Project) { finished <- p }
	stopped := make(chan struct{})
	go func() { s.Run(ctx); close(stopped) }()
	defer func() { cancel(); <-stopped }()
	a := &App{syncer: s, work: ctx}

	root := filepath.Join(t.TempDir(), "Live test")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("made by a Split Sink test; delete me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddProject(root); err != nil {
		t.Fatal(err)
	}
	if err := a.MakeRepo(root); err != nil {
		t.Fatal(err)
	}
	offer, err := a.OfferGitHub(root)
	if err != nil || offer.Account == "" || offer.Name != "Live-test" {
		t.Fatalf("offer: %+v %v", offer, err)
	}
	if err := a.CreateOnGitHub(root, name, true); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-finished:
		if p.Status != syncer.Synced || p.Git != syncer.GitOnline {
			t.Errorf("synced: %+v", p)
		}
	case <-ctx.Done():
		t.Fatal("the sync didn't finish")
	}
	git := func(args ...string) string {
		out, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	if online, _, _ := strings.Cut(git("ls-remote", "origin", "HEAD"), "\t"); online != git("rev-parse", "HEAD") {
		t.Error("the online copy has another version")
	}
	if config, err := os.ReadFile(filepath.Join(root, ".git", "config")); err != nil || strings.Contains(string(config), "@") {
		t.Errorf("a login in the project's settings, or none: %v", err)
	}
}
