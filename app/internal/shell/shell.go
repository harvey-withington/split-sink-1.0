// Package shell adds Split Sink to Windows for the current user: the Explorer
// menu and starting with Windows. Neither needs admin rights.
package shell

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
)

// Feature is something the user can turn on and off.
type Feature string

const (
	// ExplorerMenu is the Split Sink menu when right-clicking a folder, or the
	// empty space in one.
	ExplorerMenu Feature = "explorerMenu"
	// StartWithWindows starts the app in the tray.
	StartWithWindows Feature = "startWithWindows"
)

// Features are all of them.
var Features = []Feature{ExplorerMenu, StartWithWindows}

var (
	runValue = instance.Key()
	menuKey  = instance.Key()
)

const (
	// separatorBefore is ECF_SEPARATORBEFORE.
	separatorBefore = 0x20
	// maxAccounts keeps the menu within the 16 items Explorer shows.
	maxAccounts = 9
)

// legacyKeys are the menu entries of the first builds.
var legacyKeys = []string{instance.Key() + ".SyncTo", instance.Key() + ".SyncNow"}

// places are where the menu appears, and how Explorer passes the folder.
var places = []struct{ path, folder string }{
	{`Directory\shell\`, `"%1"`},
	{`Directory\Background\shell\`, `"%V"`},
}

// Account is a destination in the menu. Its name goes on the command line, and
// its label is what the user sees.
type Account struct{ Name, Label string }

type item struct {
	key, label, args string
	separator        bool
}

// items is the menu. Explorer draws it, so these strings live here and not in
// the frontend's locales.
func items(accounts []Account) []item {
	var menu []item
	for i, account := range accounts[:min(len(accounts), maxAccounts)] {
		menu = append(menu, item{key: fmt.Sprintf("1%d", i), label: account.Label, args: "--send-to cloud:" + account.Name})
	}
	if len(accounts) == 0 {
		menu = append(menu, item{key: "10", label: "Google Drive or elsewhere…", args: "--sync-to"})
	}
	return append(menu,
		item{key: "20", label: "Nowhere, this PC only", args: "--send-to nowhere"},
		item{key: "21", label: "Default (git)", args: "--send-to git"},
		item{key: "30", label: "Sync now", args: "--sync-now", separator: true},
		item{key: "31", label: "Open in " + instance.Title(), args: "--open-project"},
		item{key: "40", label: "Add a project…", args: "--add-project", separator: true},
	)
}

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
		return s.isOurs(s.key(places[0].path+menuKey+`\shell\30\command`), "") ||
			s.isOurs(s.key(places[0].path+legacyKeys[1]+`\command`), "")
	case StartWithWindows:
		return s.isOurs(s.run, runValue)
	}
	return false
}

// Set turns a feature on or off. The accounts are for the Explorer menu.
func (s *Shell) Set(f Feature, on bool, accounts []Account) error {
	switch f {
	case ExplorerMenu:
		return s.SetExplorerMenu(on, accounts)
	case StartWithWindows:
		return s.SetStartWithWindows(on)
	}
	return fmt.Errorf("unknown feature %q", f)
}

// SetExplorerMenu puts the menu in Explorer, with the accounts as
// destinations, or takes it out.
func (s *Shell) SetExplorerMenu(on bool, accounts []Account) error {
	var errs []error
	for _, place := range places {
		for _, key := range append([]string{menuKey}, legacyKeys...) {
			errs = append(errs, deleteTree(s.key(place.path+key)))
		}
		if !on {
			continue
		}
		menu := s.key(place.path + menuKey)
		errs = append(errs,
			setValue(menu, "MUIVerb", instance.Title()),
			setValue(menu, "Icon", `"`+s.exe+`",0`),
			setValue(menu, "SubCommands", ""), // empty: the items are in the keys below
		)
		for _, it := range items(accounts) {
			path := menu + `\shell\` + it.key
			errs = append(errs, setValue(path, "MUIVerb", it.label), setValue(path+`\command`, "", s.command(it.args+" "+place.folder)))
			if it.separator {
				errs = append(errs, setNumber(path, "CommandFlags", separatorBefore))
			}
		}
	}
	return errors.Join(errs...)
}

// SetStartWithWindows starts the app in the tray at sign-in, or stops that.
func (s *Shell) SetStartWithWindows(on bool) error {
	if !on {
		return deleteValue(s.run, runValue)
	}
	return setValue(s.run, runValue, s.command("--tray"))
}

func (s *Shell) command(args string) string { return `"` + s.exe + `" ` + args }

func (s *Shell) key(path string) string { return s.classes + `\` + path }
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

func setNumber(path, name string, value uint32) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, value)
}

// deleteTree deletes a key and everything in it.
func deleteTree(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return unlessMissing(err)
	}
	names, err := k.ReadSubKeyNames(-1)
	k.Close()
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := deleteTree(path + `\` + name); err != nil {
			return err
		}
	}
	return unlessMissing(registry.DeleteKey(registry.CURRENT_USER, path))
}
func unlessMissing(err error) error {
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
