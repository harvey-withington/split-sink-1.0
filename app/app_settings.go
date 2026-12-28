package main

import (
	"context"
	"errors"
	"os/exec"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/shell"
)

const gitDownload = "https://git-scm.com/downloads/win"

// Connect signs in to Google in the browser and returns when that is done.
func (a *App) Connect(nickname string) error {
	ctx, cancel := context.WithCancel(a.work)
	defer cancel()
	a.mu.Lock()
	if a.cancelSignIn != nil {
		a.mu.Unlock()
		return errors.New("a sign-in is already open in the browser")
	}
	a.cancelSignIn = cancel
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.cancelSignIn = nil
		a.mu.Unlock()
	}()

	err := a.cloud.SignIn(ctx, nickname, func(url string) { runtime.BrowserOpenURL(a.ctx, url) })
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		return err
	}
	a.show()
	a.changed()
	return nil
}

// CancelConnect stops waiting for the browser.
func (a *App) CancelConnect() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelSignIn != nil {
		a.cancelSignIn()
	}
}

// Disconnect forgets an account's login on this PC.
func (a *App) Disconnect(nickname string) error {
	if err := a.cloud.Remove(nickname); err != nil {
		return err
	}
	a.changed()
	return nil
}

// SetFeature turns the Explorer menu or starting with Windows on or off.
func (a *App) SetFeature(feature shell.Feature, on bool) error {
	if err := a.shell.Set(feature, on); err != nil {
		return err
	}
	a.changed()
	return nil
}

// SetGitIdentity tells git whose name to put on versions.
func (a *App) SetGitIdentity(name, email string) error {
	return gitrepo.SetIdentity(a.work, name, email)
}

// DownloadGit opens the page with the Git for Windows installer.
func (a *App) DownloadGit() { runtime.BrowserOpenURL(a.ctx, gitDownload) }

// PickFolder shows the folder picker, starting in dir; "" when cancelled.
func (a *App) PickFolder(title, dir string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title, DefaultDirectory: dir})
}

// OpenDataFolder shows the app's settings folder in Explorer.
func (a *App) OpenDataFolder() error { return exec.Command("explorer.exe", a.dir).Start() }
