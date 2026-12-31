package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
	"github.com/harvey-withington/split-sink-1.0/app/internal/settings"
	"github.com/harvey-withington/split-sink-1.0/app/internal/suggest"
)

// newTestApp is an app without a window: a.changed does nothing.
func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	dir := t.TempDir()
	accounts, err := cloud.Open(dir, &cloud.MemorySecrets{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewApp(accounts, dir, launch.Intent{})
	if err != nil {
		t.Fatal(err)
	}
	a.quiet = true
	t.Cleanup(a.stop)
	return a
}

func ask(t *testing.T, a *App, kind control.Kind, method string, r request) (string, error) {
	t.Helper()
	params, _ := json.Marshal(r)
	got, err := controller{a}.Call(t.Context(), control.Client{Kind: kind, Name: "Claude Code"}, method, params)
	raw, _ := json.Marshal(got)
	return string(raw), err
}

func isRefused(err error, reason control.Reason) bool {
	var refusal *control.Error
	return errors.As(err, &refusal) && refusal.Data.Reason == reason
}

func TestWhatAnAIMayDo(t *testing.T) {
	a := newTestApp(t)
	root := filepath.Join(t.TempDir(), "film")
	other := filepath.Join(t.TempDir(), "other")
	for _, dir := range []string{filepath.Join(root, "assets"), other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.AddProject(root); err != nil {
		t.Fatal(err)
	}

	for name := range methods {
		if _, err := ask(t, a, control.KindAI, name, request{Root: root}); !isRefused(err, control.ReasonAIOff) {
			t.Errorf("%s while AI access is off: %v", name, err)
		}
	}
	if err := a.SetAIAccess(true); err != nil {
		t.Fatal(err)
	}
	if saved, err := settings.Open(a.dir); err != nil || !saved.Get().AIAccess {
		t.Errorf("not saved: %v", err)
	}
	// Written out, so that a new method isn't open to an AI by accident.
	for name, m := range methods {
		open := strings.Contains(" state find changes sync suggest show ", " "+name+" ")
		if open == m.decides {
			t.Errorf("%s: decides is %v", name, m.decides)
		}
		if _, err := ask(t, a, control.KindAI, name, request{Root: other}); m.decides && !isRefused(err, control.ReasonNotAllowed) {
			t.Errorf("an AI may %s: %v", name, err)
		}
	}
	if _, err := ask(t, a, control.KindAI, "sync", request{Root: other}); !isRefused(err, control.ReasonNotAllowed) {
		t.Errorf("a folder that isn't on the list: %v", err)
	}

	if got, err := ask(t, a, control.KindAI, "find", request{Folder: filepath.Join(root, "assets")}); err != nil || !strings.Contains(got, `"listed":true`) {
		t.Errorf("find: %s %v", got, err)
	}
	give := func(s suggest.Suggestion) error {
		_, err := ask(t, a, control.KindAI, "suggest", request{Root: root, Suggestions: []suggest.Suggestion{s}})
		return err
	}
	if err := give(suggest.Suggestion{Path: "assets", To: "cloud", Account: "nobody"}); err == nil {
		t.Error("an account that isn't there")
	}
	if err := give(suggest.Suggestion{Path: "../other", To: "nowhere"}); err == nil {
		t.Error("a folder outside the project")
	}
	if err := give(suggest.Suggestion{Path: "assets", To: "nowhere", Reason: "They can be made again"}); err != nil {
		t.Fatal(err)
	}
	waiting := a.State().Suggestions[root]
	if len(waiting) != 1 || waiting[0].By != "Claude Code" || waiting[0].Why != suggest.Program {
		t.Fatalf("%+v", waiting)
	}
	if len(a.State().Projects[0].Folders) != 0 {
		t.Error("a suggestion was carried out")
	}
	if err := a.Accept(root, waiting); err != nil {
		t.Fatal(err)
	}
	if s := a.State(); len(s.Suggestions) != 0 || len(s.Projects[0].Folders) != 1 {
		t.Errorf("%+v", s)
	}
}

func TestAProjectOfTheEverydayApp(t *testing.T) {
	a := newTestApp(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".split-sink"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".split-sink", "project.json"), []byte(`{"version":1,"name":"Film"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, theirs := range [][]string{nil, {root}} {
		a.syncer.Elsewhere = func() ([]string, error) { return theirs, nil }
		got, err := ask(t, a, control.KindEditor, "find", request{Folder: root})
		if err != nil || strings.Contains(got, `"elsewhere":true`) != (theirs != nil) || !strings.Contains(got, `"listed":false`) {
			t.Errorf("%v: %s %v", theirs, got, err)
		}
	}
}

func TestSyncAndWait(t *testing.T) {
	a := newTestApp(t)
	root := filepath.Join(t.TempDir(), "notes")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddProject(root); err != nil {
		t.Fatal(err)
	}
	a.SetPaused(true)
	if got, err := ask(t, a, control.KindCommandLine, "sync", request{Root: root}); err != nil || !strings.Contains(got, `"status":"queued"`) {
		t.Errorf("paused: %s %v", got, err)
	}
	a.SetPaused(false)
	ctx, cancel := context.WithCancel(a.work)
	ran := make(chan struct{})
	go func() { a.syncer.Run(ctx); close(ran) }()
	defer func() { cancel(); <-ran }()
	got, err := ask(t, a, control.KindCommandLine, "sync", request{Root: strings.ToUpper(root), Note: "A note"})
	if err != nil || !strings.Contains(got, `"status":"synced"`) || !strings.Contains(got, `"startedBy":"Claude Code"`) {
		t.Errorf("%s %v", got, err)
	}
}
