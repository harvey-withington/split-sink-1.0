// Command SplitSink is the Split Sink desktop app.
package main

import (
	"context"
	"embed"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	syswindows "golang.org/x/sys/windows"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
)

// version is set by scripts/release.ps1.
var version = "dev"

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := run(); err != nil {
		slog.Error("Split Sink stopped", "error", err)
		if !isCommand(os.Args[1:]) {
			title, _ := syswindows.UTF16PtrFromString(instance.Title())
			text, _ := syswindows.UTF16PtrFromString(err.Error())
			_, _ = syswindows.MessageBox(0, text, title, syswindows.MB_ICONERROR)
		}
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

	accounts, err := cloud.Open(dir, cloud.CredentialManager{Service: instance.Key()})
	if err != nil {
		return err
	}
	if isCommand(os.Args[1:]) {
		return runCommand(os.Args[1:], dir, accounts)
	}
	cwd, _ := os.Getwd()
	first := launch.Parse(os.Args[1:], cwd)
	app, err := NewApp(accounts, dir, first)
	if err != nil {
		return err
	}
	leaveStart, err := enterStart(instance.ID(dir))
	if err != nil {
		return err
	}
	return wails.Run(&options.App{
		Title:     instance.Title(),
		Width:     1040,
		Height:    700,
		MinWidth:  720,
		MinHeight: 480,
		// --bg-base, so the window doesn't flash white as it opens.
		BackgroundColour: &options.RGBA{R: 24, G: 24, B: 27, A: 255},
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true},
		// The app shows it when a launch asks for it. Wails would do so whenever the
		// page has loaded, even if the user has closed it by then.
		StartHidden: true,
		// Closing the window leaves the app in the tray.
		HideWindowOnClose: true,
		AssetServer:       &assetserver.Options{Assets: assets},
		Bind:              []any{app},
		OnStartup: func(ctx context.Context) {
			leaveStart() // other launches can reach this one by now
			app.startup(ctx)
		},
		OnShutdown: app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: instance.ID(dir),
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

// dataDir is where the app keeps its settings. It makes the folder.
func dataDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir, err := instance.DataDir(filepath.Dir(exe))
	if err != nil {
		return "", err
	}
	return dir, os.MkdirAll(dir, 0o700)
}

// allowForeground lets the running app bring its window forward for this
// launch. Windows gives that right to the process Explorer started, which for
// a second launch is not the one with the window.
func allowForeground() {
	const anyProcess = ^uintptr(0) // ASFW_ANY
	_, _, _ = syswindows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(anyProcess)
}
