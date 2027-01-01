package vscode

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func bundle(t *testing.T, path, version, code string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for name, content := range map[string]string{"extension/package.json": `{"version": "` + version + `"}`, "extension/out/extension.js": code} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestStatusAndInstall(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Split Sink & more") // names that cmd.exe trips over
	v := VSCode{
		Extension:  filepath.Join(dir, File),
		Programs:   []string{filepath.Join(dir, "none", "code.cmd"), filepath.Join(dir, "VS Code", "bin", "code.cmd")},
		Extensions: filepath.Join(dir, "extensions"),
	}
	check := func(want Status) {
		t.Helper()
		if got, err := v.Status(); err != nil || got != want {
			t.Errorf("%q, want %q (%v)", got, want, err)
		}
	}
	installed := func(version, code string) {
		write(t, filepath.Join(v.Extensions, "extensions.json"), `[{"identifier": {"id": "a.b"}, "version": "9.0.0", "relativeLocation": "a.b-9.0.0"},
			{"identifier": {"id": "Good-Egg-Software.split-sink"}, "version": "`+version+`", "relativeLocation": "ours"}]`)
		write(t, filepath.Join(v.Extensions, "ours", "out", "extension.js"), code)
	}
	write(t, filepath.Join(dir, "x"), "")
	check(NotBundled)
	bundle(t, v.Extension, "0.10.0", "new")
	check(NoVSCode)
	if err := v.Install(t.Context()); err == nil {
		t.Error("installed without VS Code")
	}

	said := filepath.Join(dir, "said.txt")
	write(t, v.Programs[1], "@echo off\r\n>\"%~dp0..\\..\\said.txt\" echo %1^|%2^|%3\r\n")
	check(Missing)
	if err := v.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(said); strings.TrimSpace(string(got)) != `--install-extension|"`+v.Extension+`"|--force` {
		t.Errorf("VS Code was told %q", got)
	}
	write(t, v.Programs[1], "@echo no room\r\n@exit /b 1\r\n")
	if err := v.Install(t.Context()); err == nil || !strings.Contains(err.Error(), "no room") {
		t.Errorf("what went wrong isn't said: %v", err)
	}

	installed("0.9.0", "old")
	check(Older)
	installed("0.10.0", "old")
	check(Older)
	installed("0.10.0", "new")
	check(Current)
	installed("0.11.0", "from the Marketplace")
	check(Current)
}
