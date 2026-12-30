// Package instance says which Split Sink this is: the everyday app, or a test
// build that lives beside it with a name, settings and logins of its own. The
// command line uses it too, to find the running app.
package instance

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// channel is "" for the everyday app. scripts/release.ps1 sets it for a build
// to be tested beside that.
var channel = ""

// next is the only other channel so far.
const next = "next"

// DataDirVariable moves the app's settings, for trying it without touching the
// real ones.
const DataDirVariable = "SPLITSINK_DATA_DIR"

// portableMarker is a file in the portable zip, beside the app.
const portableMarker = "portable"

// CommandLine is the program for scripts and AI tools, beside the app.
const CommandLine = "split-sink.exe"

const everydayKey = "SplitSink"

// Title is the app's name as people see it.
func Title() string {
	if channel == next {
		return "Split Sink Next"
	}
	return "Split Sink"
}

// Key is the app's name in the registry, the credential store and file names.
func Key() string {
	if channel == next {
		return everydayKey + "Next"
	}
	return everydayKey
}

// IsEveryday is false for a test build.
func IsEveryday() bool { return channel == "" }

// DataDir is where the app in exeDir keeps its settings: %APPDATA%\SplitSink, or
// for the portable app a folder beside it. Logins are in Credential Manager for
// both. The folder may not be there yet.
func DataDir(exeDir string) (string, error) {
	if dir := os.Getenv(DataDirVariable); dir != "" {
		return dir, nil
	}
	if _, err := os.Stat(filepath.Join(exeDir, portableMarker)); err == nil {
		return filepath.Join(exeDir, "data"), nil
	}
	base, err := os.UserConfigDir()
	return filepath.Join(base, Key()), err
}

// EverydayDataDir is the settings folder of the installed everyday app.
func EverydayDataDir() (string, error) {
	base, err := os.UserConfigDir()
	return filepath.Join(base, everydayKey), err
}

// ID is the same for every launch using the same data folder. The VS Code
// extension works it out in the same way.
func ID(dataDir string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dataDir))))
	return "split-sink-" + hex.EncodeToString(sum[:8])
}
