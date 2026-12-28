// Package shell adds Split Sink to Windows for the current user: the Explorer
// menu and starting with Windows. Neither needs admin rights.
package shell

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Feature is something the user can turn on and off.
type Feature string

const (
	// ExplorerMenu is Sync to… and Sync now when right-clicking a folder.
	ExplorerMenu Feature = "explorerMenu"
	// StartWithWindows starts the app in the tray.
	StartWithWindows Feature = "startWithWindows"
)

// Explorer draws its own menu, so these strings live here and not in the
// frontend's locales.
var verbs = []struct{ key, label, flag string }{
	{"SplitSink.SyncTo", "Sync to…", "--sync-to"},
	{"SplitSink.SyncNow", "Sync now", "--sync-now"},
}

const runValue = "SplitSink"

// Shell is where one executable is registered, under HKEY_CURRENT_USER.
type Shell struct {
	exe     string
	classes string
	run     string
}

// Open is for the running executable.
func Open() (*Shell, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &Shell{exe: exe, classes: `Software\Classes`, run: `Software\Microsoft\Windows\CurrentVersion\Run`}, nil
}

// On reports whether a feature is on for this executable. Entries left by a
// copy of the app somewhere else count as off; turning it on replaces them.
func (s *Shell) On(f Feature) bool {
	switch f {
	case ExplorerMenu:
		for _, verb := range verbs {
			if !s.isOurs(s.verbPath(verb.key)+`\command`, "") {
				return false
			}
		}
		return true
	case StartWithWindows:
		return s.isOurs(s.run, runValue)
	}
	return false
}

// Set turns a feature on or off.
func (s *Shell) Set(f Feature, on bool) error {
	switch f {
	case ExplorerMenu:
		for _, verb := range verbs {
			if err := s.setVerb(verb.key, verb.label, verb.flag, on); err != nil {
				return err
			}
		}
		return nil
	case StartWithWindows:
		if !on {
			return deleteValue(s.run, runValue)
		}
		return setValue(s.run, runValue, s.command("--tray"))
	}
	return fmt.Errorf("unknown feature %q", f)
}

func (s *Shell) command(args string) string { return `"` + s.exe + `" ` + args }

func (s *Shell) verbPath(key string) string { return s.classes + `\Directory\shell\` + key }

func (s *Shell) setVerb(key, label, flag string, on bool) error {
	path := s.verbPath(key)
	if !on {
		return errors.Join(deleteKey(path+`\command`), deleteKey(path))
	}
	return errors.Join(
		setValue(path, "", label),
		setValue(path, "Icon", `"`+s.exe+`",0`),
		setValue(path+`\command`, "", s.command(flag+` "%1"`)),
	)
}

func (s *Shell) isOurs(path, name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	value, _, err := k.GetStringValue(name)
	return err == nil && strings.HasPrefix(strings.ToLower(value), strings.ToLower(s.command("")))
}

func setValue(path, name, value string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, value)
}

func deleteValue(path, name string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err == nil {
		defer k.Close()
		err = k.DeleteValue(name)
	}
	return unlessMissing(err)
}

func deleteKey(path string) error {
	return unlessMissing(registry.DeleteKey(registry.CURRENT_USER, path))
}

func unlessMissing(err error) error {
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
