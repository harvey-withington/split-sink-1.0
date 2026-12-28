package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ShowInExplorer opens a folder in Explorer, or the folder of a file with the
// file selected. What isn't there opens the nearest folder above it that is.
func (a *App) ShowInExplorer(path string) error {
	args, err := explorerArgs(path)
	if err != nil {
		return err
	}
	cmd := exec.Command("explorer.exe")
	// Explorer has its own rules for quotes, which Go's don't match.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "explorer.exe " + args}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // its exit code says nothing
	return nil
}

func explorerArgs(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.Contains(path, `"`) {
		return "", fmt.Errorf("%s isn't a full path", path)
	}
	for at := filepath.Clean(path); ; at = filepath.Dir(at) {
		info, err := os.Stat(at)
		switch {
		case err == nil && !info.IsDir():
			return `/select,"` + at + `"`, nil
		case err == nil && strings.HasSuffix(at, `\`): // a drive, whose \" would be misread
			return at, nil
		case err == nil:
			return `"` + at + `"`, nil
		case !errors.Is(err, os.ErrNotExist) || filepath.Dir(at) == at:
			return "", err
		}
	}
}

// CopyText puts text on the clipboard.
func (a *App) CopyText(text string) error { return runtime.ClipboardSetText(a.ctx, text) }
