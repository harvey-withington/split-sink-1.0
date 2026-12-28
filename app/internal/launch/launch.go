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
	// ActionSendTo sends Path to Dest without asking.
	ActionSendTo Action = "send-to"
	// ActionSyncNow syncs the project Path belongs to.
	ActionSyncNow Action = "sync-now"
	// ActionDownload fetches the files that Path's project lacks on this PC.
	ActionDownload Action = "download"
	// ActionAddProject makes Path a project.
	ActionAddProject Action = "add-project"
	// ActionOpenProject shows the project Path belongs to.
	ActionOpenProject Action = "open-project"
	// ActionSaveVersion asks for a note for a version of Path's project.
	ActionSaveVersion Action = "save-version"
)

// Intent is a parsed command line.
type Intent struct {
	Action Action `json:"action"`
	Path   string `json:"path"`
	// Dest is where ActionSendTo sends Path: "git", "nowhere" or
	// "cloud:<account>".
	Dest string `json:"dest"`
}

// Parse reads args (without the program name). Relative paths are resolved
// against dir, the folder the launch came from: a second launch's is not the
// running app's. Anything not understood just opens the window.
func Parse(args []string, dir string) Intent {
	open := Intent{Action: ActionOpen}
	if len(args) == 0 {
		return open
	}
	in, args := Intent{Action: Action(strings.TrimPrefix(args[0], "--"))}, args[1:]
	switch in.Action {
	case ActionTray:
		return in
	case ActionSendTo:
		if len(args) == 0 {
			return open
		}
		in.Dest, args = args[0], args[1:]
	case ActionSyncTo, ActionSyncNow, ActionDownload, ActionAddProject, ActionOpenProject, ActionSaveVersion:
	default:
		return open
	}
	if len(args) == 0 || args[0] == "" {
		return open
	}
	in.Path = folder(args[0], dir)
	return in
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
