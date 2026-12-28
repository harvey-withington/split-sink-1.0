package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExplorerArgs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "été, two")
	file := filepath.Join(dir, "a b.txt")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	drive := filepath.VolumeName(dir) + `\`
	for path, want := range map[string]string{
		dir:                               `"` + dir + `"`,
		file:                              `/select,"` + file + `"`,
		filepath.Join(dir, "gone", "far"): `"` + dir + `"`,
		drive:                             drive,
		"relative":                        "",
		dir + `" /root,"C:\`:              "",
	} {
		if got, err := explorerArgs(path); got != want || (err != nil) != (want == "") {
			t.Errorf("%s: %s %v", path, got, err)
		}
	}
}
