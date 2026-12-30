package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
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
	a.refreshMenu()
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

// RecipeList is what this PC can connect to, apart from Google Drive.
type RecipeList struct {
	Recipes []cloud.Recipe `json:"recipes"`
	// Folder is where the user puts recipes from others.
	Folder string `json:"folder"`
}

// Recipes lists the services that ConnectPlace can connect.
func (a *App) Recipes() (RecipeList, error) {
	folder := a.cloud.RecipesFolder()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return RecipeList{}, err
	}
	recipes, err := a.cloud.Recipes()
	return RecipeList{Recipes: recipes, Folder: folder}, err
}

// ApproveRecipe allows a recipe from someone else, as it was shown.
func (a *App) ApproveRecipe(id, hash string) error { return a.cloud.Approve(id, hash) }

// ConnectPlace connects a service by its recipe, with the answers to the recipe's
// questions, or changes how an account is reached.
func (a *App) ConnectPlace(nickname, recipe string, answers map[string]string) error {
	if err := a.cloud.Connect(a.work, nickname, recipe, answers); err != nil {
		return err
	}
	a.refreshMenu()
	a.changed()
	return nil
}

// Disconnect forgets an account's login on this PC.
func (a *App) Disconnect(nickname string) error {
	if err := a.cloud.Remove(nickname); err != nil {
		return err
	}
	a.refreshMenu()
	a.changed()
	return nil
}

// refreshMenu brings the accounts in Explorer's menu up to date. A trial run
// with settings of its own leaves the real menu alone.
func (a *App) refreshMenu() {
	if os.Getenv(instance.DataDirVariable) != "" || !a.shell.On(shell.ExplorerMenu) {
		return
	}
	if err := a.shell.SetExplorerMenu(true, menuAccounts(a.cloud)); err != nil {
		slog.Error("Explorer menu", "error", err)
	}
}

// menuAccounts are the accounts as Explorer's menu shows them.
func menuAccounts(accounts *cloud.Cloud) []shell.Account {
	out := []shell.Account{}
	for _, account := range accounts.Accounts() {
		out = append(out, shell.Account{Name: account.Name, Label: account.Label()})
	}
	return out
}

// SetFeature turns the Explorer menu or starting with Windows on or off.
func (a *App) SetFeature(feature shell.Feature, on bool) error {
	if err := a.shell.Set(feature, on, menuAccounts(a.cloud)); err != nil {
		return err
	}
	a.changed()
	return nil
}

// GitIdentity is whose name goes on versions.
type GitIdentity struct {
	GitMissing bool   `json:"gitMissing"`
	Name       string `json:"name"`
	Email      string `json:"email"`
}

// GetGitIdentity reads the name and address from the user's git settings.
func (a *App) GetGitIdentity() (GitIdentity, error) {
	name, email, err := gitrepo.Identity(a.work)
	if errors.Is(err, gitrepo.ErrGitMissing) {
		return GitIdentity{GitMissing: true}, nil
	}
	return GitIdentity{Name: name, Email: email}, err
}

// SetGitIdentity tells git whose name to put on versions.
func (a *App) SetGitIdentity(name, email string) error {
	return gitrepo.SetIdentity(a.work, name, email)
}

// DownloadGit opens the page with the Git for Windows installer.
func (a *App) DownloadGit() { runtime.BrowserOpenURL(a.ctx, gitDownload) }

// PickFolder shows the folder picker, starting in dir; "" when cancelled.
func (a *App) PickFolder(title, dir string) (string, error) {
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title, DefaultDirectory: dir})
	if err != nil && strings.Contains(err.Error(), pickCancelled) {
		return "", nil
	}
	return folder, err
}

// pickCancelled is what Wails' folder picker says when it is closed without a
// choice. Wails has no error for it that can be told apart in another way.
const pickCancelled = "shellItem is nil"
