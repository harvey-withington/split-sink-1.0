package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/shell"
)

func TestParseFeatures(t *testing.T) {
	both := []shell.Feature{shell.ExplorerMenu, shell.StartWithWindows}
	for _, tc := range []struct {
		args []string
		want []shell.Feature
	}{
		{nil, nil},
		{[]string{""}, nil},
		{[]string{"explorerMenu,startWithWindows,"}, both},
	} {
		if got, err := parseFeatures(tc.args); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %v %v", tc.args, got, err)
		}
	}
	if _, err := parseFeatures([]string{"explorerMenu,nope"}); err == nil {
		t.Error("an unknown feature was accepted")
	}
}

func TestQuitRunning(t *testing.T) {
	id := fmt.Sprintf("split-sink-test-%d", os.Getpid())
	if err := quitRunning(id, time.Second); err != nil {
		t.Errorf("nothing running: %v", err)
	}
	asked := make(chan struct{})
	if err := onQuitCommand(id, func() { close(asked) }); err != nil {
		t.Fatal(err)
	}
	// This process stands in for an app that is told, but never ends.
	if err := quitRunning(id, 300*time.Millisecond); err == nil {
		t.Error("didn't notice that the app is still running")
	}
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Error("the app wasn't told")
	}
}

func TestDefaultDataDir(t *testing.T) {
	exeDir := t.TempDir()
	t.Setenv("APPDATA", `C:\Users\someone\AppData\Roaming`)
	if got, err := defaultDataDir(exeDir); err != nil || got != `C:\Users\someone\AppData\Roaming\SplitSink` {
		t.Errorf("installed: %s %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(exeDir, portableMarker), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := defaultDataDir(exeDir); err != nil || got != filepath.Join(exeDir, "data") {
		t.Errorf("portable: %s %v", got, err)
	}
}
