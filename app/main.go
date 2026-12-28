// Command SplitSink is the Split Sink desktop app.
package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	syswindows "golang.org/x/sys/windows"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := run(); err != nil {
		slog.Error("Split Sink stopped", "error", err)
		title, _ := syswindows.UTF16PtrFromString("Split Sink")
		text, _ := syswindows.UTF16PtrFromString(err.Error())
		_, _ = syswindows.MessageBox(0, text, title, syswindows.MB_ICONERROR)
		os.Exit(1)
	}
}

func run() error {
	allowForeground()
	dir, err := dataDir()
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "split-sink.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	slog.SetDefault(slog.New(slog.NewTextHandler(logFile, nil)))

	accounts, err := cloud.Open(dir, cloud.CredentialManager{Service: "SplitSink"})
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	first := launch.Parse(os.Args[1:], cwd)
	app, err := NewApp(accounts, dir, first)
	if err != nil {
		return err
	}
	return wails.Run(&options.App{
		Title:       "Split Sink",
		Width:       760,
		Height:      640,
		MinWidth:    480,
		MinHeight:   400,
		StartHidden: !first.ShowsWindow(),
		// Closing the window leaves the app in the tray.
		HideWindowOnClose: true,
		AssetServer:       &assetserver.Options{Assets: assets},
		Bind:              []any{app},
		OnStartup:         app.startup,
		OnShutdown:        app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: instanceID(dir),
			OnSecondInstanceLaunch: func(second options.SecondInstanceData) {
				app.launched(launch.Parse(second.Args, second.WorkingDirectory))
			},
		},
		Windows: &windows.Options{
			Theme:               windows.SystemDefault,
			WebviewUserDataPath: filepath.Join(dir, "webview"),
		},
	})
}

// dataDir is %APPDATA%\SplitSink, or SPLITSINK_DATA_DIR for trying the app
// without touching the real one.
func dataDir() (string, error) {
	dir := os.Getenv("SPLITSINK_DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "SplitSink")
	}
	return dir, os.MkdirAll(dir, 0o700)
}

// instanceID is the same for every launch using the same data folder.
func instanceID(dir string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dir))))
	return "split-sink-" + hex.EncodeToString(sum[:8])
}

// allowForeground lets the running app bring its window forward for this
// launch. Windows gives that right to the process Explorer started, which for
// a second launch is not the one with the window.
func allowForeground() {
	const anyProcess = ^uintptr(0) // ASFW_ANY
	_, _, _ = syswindows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(anyProcess)
}
