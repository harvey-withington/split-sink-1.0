package shell

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Uses a key of its own in the real registry, never Explorer's.
func TestFeatures(t *testing.T) {
	const base = `Software\SplitSink-test`
	s := &Shell{exe: `C:\Program Files\Split Sink\SplitSink.exe`, classes: base + `\Classes`, run: base + `\Run`}
	t.Cleanup(func() {
		for _, path := range []string{`\Classes\Directory\shell`, `\Classes\Directory`, `\Classes`, `\Run`, ``} {
			if err := deleteKey(base + path); err != nil {
				t.Errorf("left behind %s: %v", path, err)
			}
		}
	})
	for _, f := range []Feature{ExplorerMenu, StartWithWindows} {
		if err := s.Set(f, false); err != nil || s.On(f) {
			t.Errorf("%s: off when already off: %v", f, err)
		}
		if err := s.Set(f, true); err != nil || !s.On(f) {
			t.Errorf("%s: on: %v", f, err)
		}
		elsewhere := *s
		elsewhere.exe = `D:\SplitSink.exe`
		if elsewhere.On(f) {
			t.Errorf("%s: on for another copy of the app", f)
		}
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, s.verbPath("SplitSink.SyncTo")+`\command`, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	got, _, _ := k.GetStringValue("")
	k.Close()
	if want := `"C:\Program Files\Split Sink\SplitSink.exe" --sync-to "%1"`; got != want {
		t.Errorf("command: %s", got)
	}
	for _, f := range []Feature{ExplorerMenu, StartWithWindows} {
		if err := s.Set(f, false); err != nil || s.On(f) {
			t.Errorf("%s: off again: %v", f, err)
		}
	}
}
