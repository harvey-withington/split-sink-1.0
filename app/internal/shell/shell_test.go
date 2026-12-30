package shell

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func read(t *testing.T, path, name string) string {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		t.Errorf("%s: %v", path, err)
		return ""
	}
	defer k.Close()
	value, _, err := k.GetStringValue(name)
	if err != nil {
		t.Errorf("%s: %v", path, err)
	}
	return value
}

func exists(path string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err == nil {
		k.Close()
	}
	return err == nil
}

// Uses a key of its own in the real registry, never Explorer's.
func testShell(t *testing.T) *Shell {
	t.Helper()
	base := `Software\SplitSink-` + t.Name()
	t.Cleanup(func() {
		if err := deleteTree(base); err != nil {
			t.Error(err)
		}
	})
	return &Shell{exe: `C:\Program Files\Split Sink\SplitSink.exe`, classes: base + `\Classes`, run: base + `\Run`}
}

func TestExplorerMenu(t *testing.T) {
	s := testShell(t)
	const theirs = `Directory\shell\Other`
	if err := setValue(s.key(theirs), "", "another app's"); err != nil {
		t.Fatal(err)
	}
	if err := setValue(s.key(`Directory\shell\SplitSink.SyncNow\command`), "", s.command(`--sync-now "%1"`)); err != nil {
		t.Fatal(err)
	}
	if !s.On(ExplorerMenu) {
		t.Error("the first builds' menu isn't recognised")
	}
	if err := s.SetExplorerMenu(true, []Account{{"personal", "Google Drive (personal)"}, {"work", "S3 (work)"}}); err != nil {
		t.Fatal(err)
	}
	if !s.On(ExplorerMenu) || exists(s.key(`Directory\shell\SplitSink.SyncNow`)) {
		t.Error("the old menu wasn't replaced")
	}
	const exe = `"C:\Program Files\Split Sink\SplitSink.exe" `
	for path, want := range map[string]string{
		`Directory\shell\SplitSink\shell\11\command`:            exe + `--send-to cloud:work "%1"`,
		`Directory\Background\shell\SplitSink\shell\30\command`: exe + `--sync-now "%V"`,
	} {
		if got := read(t, s.key(path), ""); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
	elsewhere := *s
	elsewhere.exe = `D:\SplitSink.exe`
	if elsewhere.On(ExplorerMenu) {
		t.Error("on for another copy of the app")
	}

	// An account that has gone leaves the menu.
	if err := s.SetExplorerMenu(true, nil); err != nil {
		t.Fatal(err)
	}
	if exists(s.key(`Directory\shell\SplitSink\shell\11`)) || read(t, s.key(`Directory\shell\SplitSink\shell\10`), "MUIVerb") != "Google Drive or elsewhere…" {
		t.Error("the accounts weren't brought up to date")
	}
	for range 2 { // also when it is off already
		if err := s.SetExplorerMenu(false, nil); err != nil || s.On(ExplorerMenu) || exists(s.key(`Directory\shell\SplitSink`)) {
			t.Errorf("off: %v", err)
		}
	}
	if !exists(s.key(theirs)) {
		t.Error("another app's entry was removed")
	}
}

// Explorer shows no more than 16 items in a menu.
func TestMenuFits(t *testing.T) {
	if n := len(items(make([]Account, 40))); n > 16 {
		t.Errorf("%d items", n)
	}
}

func TestStartWithWindows(t *testing.T) {
	s := testShell(t)
	for _, on := range []bool{false, true, false} {
		if err := s.SetStartWithWindows(on); err != nil || s.On(StartWithWindows) != on {
			t.Errorf("%v: %v", on, err)
		}
	}
}
