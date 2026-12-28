// Package launch turns a command line, from Explorer or a second launch, into
// what the app should do.
package launch

import (
	"path/filepath"
	"strings"
)

// Action is what a launch asks for.
type Action string

const (
	// ActionOpen shows the window.
	ActionOpen Action = "open"
	// ActionTray starts in the tray, with no window.
	ActionTray Action = "tray"
	// ActionSyncTo asks where Path should be synced.
	ActionSyncTo Action = "sync-to"
	// ActionSyncNow syncs the project Path belongs to.
	ActionSyncNow Action = "sync-now"
)

// Intent is a parsed command line.
type Intent struct {
	Action Action `json:"action"`
	Path   string `json:"path"`
}

// ShowsWindow reports whether the window should come forward.
func (in Intent) ShowsWindow() bool {
	return in.Action == ActionOpen || in.Action == ActionSyncTo
}

// Parse reads args (without the program name). Relative paths are resolved
// against dir, the folder the launch came from: a second launch's is not the
// running app's. Anything not understood just opens the window.
func Parse(args []string, dir string) Intent {
	if len(args) == 0 {
		return Intent{Action: ActionOpen}
	}
	switch args[0] {
	case "--tray":
		return Intent{Action: ActionTray}
	case "--sync-to", "--sync-now":
		if len(args) < 2 || args[1] == "" {
			return Intent{Action: ActionOpen}
		}
		return Intent{Action: Action(strings.TrimPrefix(args[0], "--")), Path: folder(args[1], dir)}
	}
	return Intent{Action: ActionOpen}
}

// folder cleans a path as Explorer passes it. For a drive root, "%1" becomes
// "D:\", whose \" Windows reads as an escaped quote, so it arrives as D:".
func folder(path, dir string) string {
	if strings.HasSuffix(path, `"`) {
		path = strings.TrimSuffix(path, `"`) + `\`
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return filepath.Clean(path)
}
