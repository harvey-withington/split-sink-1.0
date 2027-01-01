// Package vscode installs the extension that comes with the app in the user's
// VS Code.
package vscode

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// File is the extension's file, beside the app.
const File = "split-sink-vscode.vsix"

const (
	extensionID = "good-egg-software.split-sink"
	code        = "out/extension.js" // all of the extension's own code, in one file
	patience    = 2 * time.Minute
)

// Status is how things are between VS Code and the extension.
type Status string

const (
	NotBundled Status = "notBundled" // the extension isn't beside the app, as when it is run from its code
	NoVSCode   Status = "noVSCode"
	Missing    Status = "missing" // to install
	Older      Status = "older"   // to update
	Current    Status = "current" // as the one beside the app, or newer
)

// VSCode is where things are on this PC.
type VSCode struct {
	Extension  string   // the file to install
	Programs   []string // where code.cmd can be, in order
	Extensions string   // VS Code's folder of extensions
}

// Here is for this Windows user, with the app in dir.
func Here(dir string) VSCode {
	v := VSCode{Extension: filepath.Join(dir, File)}
	for _, parent := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles")} {
		v.Programs = append(v.Programs, filepath.Join(parent, "Microsoft VS Code", "bin", "code.cmd"))
	}
	if onPath, err := exec.LookPath("code.cmd"); err == nil {
		v.Programs = append(v.Programs, onPath) // such as a portable one
	}
	if home, err := os.UserHomeDir(); err == nil {
		v.Extensions = filepath.Join(home, ".vscode", "extensions")
	}
	return v
}

func (v VSCode) program() string {
	for _, program := range v.Programs {
		if _, err := os.Stat(program); err == nil {
			return program
		}
	}
	return ""
}

// Status looks without starting VS Code, which takes seconds.
func (v VSCode) Status() (Status, error) {
	bundled, err := zip.OpenReader(v.Extension)
	if errors.Is(err, os.ErrNotExist) {
		return NotBundled, nil
	}
	if err != nil {
		return "", err
	}
	defer bundled.Close()
	if v.program() == "" {
		return NoVSCode, nil
	}
	version, dir, err := v.installed()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return Missing, nil
	}
	manifest, err := read(bundled, "package.json")
	if err != nil {
		return "", err
	}
	var ours struct{ Version string }
	if err := json.Unmarshal(manifest, &ours); err != nil {
		return "", err
	}
	if version != ours.Version {
		if newer(version, ours.Version) {
			return Current, nil
		}
		return Older, nil
	}
	// Test builds don't count the version up.
	want, err := read(bundled, code)
	if err != nil {
		return "", err
	}
	if got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(code))); err != nil || !bytes.Equal(got, want) {
		return Older, nil
	}
	return Current, nil
}

func read(z *zip.ReadCloser, name string) ([]byte, error) {
	f, err := z.Open("extension/" + name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// installed finds the extension in VS Code's own list; dir is "" if it isn't there.
func (v VSCode) installed() (version, dir string, err error) {
	raw, err := os.ReadFile(filepath.Join(v.Extensions, "extensions.json"))
	if errors.Is(err, os.ErrNotExist) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	var list []struct {
		Identifier       struct{ ID string }
		Version          string
		RelativeLocation string
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return "", "", fmt.Errorf("VS Code's list of extensions: %w", err)
	}
	for _, one := range list {
		if strings.EqualFold(one.Identifier.ID, extensionID) {
			return one.Version, filepath.Join(v.Extensions, filepath.Base(one.RelativeLocation)), nil
		}
	}
	return "", "", nil
}

// newer compares versions such as 0.10.0.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return len(x) > len(y)
}

// Install installs the extension, also in place of another version.
func (v VSCode) Install(ctx context.Context) error {
	program := v.program()
	if program == "" {
		return errors.New("VS Code isn't installed on this PC")
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NO_WINDOW,
		// Written out, as cmd.exe has its own way with quotes: with /s it takes off
		// the outer ones and leaves the rest. Paths can't have quotes in them.
		CmdLine: fmt.Sprintf(`cmd.exe /d /s /c ""%s" --install-extension "%s" --force"`, program, v.Extension),
	}
	cmd.WaitDelay = time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("VS Code couldn't install the extension: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
