package conflict

import "testing"

func TestCopyName(t *testing.T) {
	taken := map[string]bool{}
	for _, test := range []struct{ file, want string }{
		{"a/cut.v2.txt", "a/cut.v2 (from Drive).txt"},
		{"a/cut.v2.txt", "a/cut.v2 (from Drive 2).txt"},
		{"b.d/notes", "b.d/notes (from Drive)"},
	} {
		got := CopyName(test.file, "Drive", func(name string) bool { return taken[name] })
		if got != test.want {
			t.Errorf("%s: %s", test.file, got)
		}
		taken[got] = true
	}
}
