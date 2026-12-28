package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
	"github.com/harvey-withington/split-sink-1.0/app/internal/tray"
)

// stateEvent carries a State to the window whenever something changes.
const stateEvent = "state"

// prototypeFolder keeps the prototype's uploads apart from real projects.
const prototypeFolder = "Split Sink/_prototype/"

// launchesKept is how many launches the window lists.
const launchesKept = 20

// Launch is one request to the running app.
type Launch struct {
	launch.Intent
	ID   int    `json:"id"`
	Time string `json:"time"`
}

// UploadStatus is where an upload stands.
type UploadStatus string

const (
	UploadRunning   UploadStatus = "running"
	UploadDone      UploadStatus = "done"
	UploadFailed    UploadStatus = "failed"
	UploadCancelled UploadStatus = "cancelled"
)

// Upload is the current or last upload.
type Upload struct {
	Folder     string         `json:"folder"`
	Account    string         `json:"account"`
	RemotePath string         `json:"remotePath"`
	Status     UploadStatus   `json:"status"`
	Error      string         `json:"error"`
	Progress   cloud.Progress `json:"progress"`
}

// State is everything the window shows.
type State struct {
	GoogleReady      bool     `json:"googleReady"`
	GoogleProblem    string   `json:"googleProblem"`
	GoogleClientPath string   `json:"googleClientPath"`
	Accounts         []string `json:"accounts"`
	Launches         []Launch `json:"launches"`
	Upload           *Upload  `json:"upload"`
}

// App is bound to the frontend: each exported method is callable from it.
type App struct {
	cloud *cloud.Cloud
	dir   string
	first launch.Intent
	tray  *tray.Tray

	// ctx is Wails' and is set once, in startup. Work runs under work, which
	// ends when the app quits.
	ctx     context.Context
	work    context.Context
	stop    context.CancelFunc
	started chan struct{}

	mu           sync.Mutex
	launches     []Launch
	launchCount  int
	upload       *Upload
	cancelUpload context.CancelFunc
	cancelSignIn context.CancelFunc
}

// NewApp makes the app for a first launch. It must have no effects: a second
// launch gets this far too, before Wails hands it to the running app.
func NewApp(accounts *cloud.Cloud, dir string, first launch.Intent) *App {
	a := &App{cloud: accounts, dir: dir, first: first, started: make(chan struct{})}
	a.work, a.stop = context.WithCancel(context.Background())
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.record(a.first)
	a.tray = tray.Start(tray.Actions{
		Open: a.show,
		Quit: func() { runtime.Quit(ctx) },
	})
	close(a.started)
}

func (a *App) shutdown(context.Context) {
	a.stop()
	a.tray.Stop()
}

// launched handles a second launch, which may come before startup is done.
func (a *App) launched(in launch.Intent) {
	a.record(in)
	go func() {
		<-a.started
		if in.ShowsWindow() {
			a.show()
		}
		a.changed()
	}()
}

func (a *App) record(in launch.Intent) {
	slog.Info("launch", "action", in.Action, "path", in.Path)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.launchCount++
	a.launches = slices.Insert(a.launches, 0, Launch{Intent: in, ID: a.launchCount, Time: time.Now().Format(time.RFC3339)})
	a.launches = a.launches[:min(len(a.launches), launchesKept)]
}

func (a *App) show() {
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}

func (a *App) changed() { runtime.EventsEmit(a.ctx, stateEvent, a.State()) }

// State is what the window shows now.
func (a *App) State() State {
	_, err := a.cloud.GoogleClient()
	problem := ""
	if err != nil && !errors.Is(err, cloud.ErrNoGoogleClient) {
		problem = err.Error()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	state := State{
		GoogleReady:      err == nil,
		GoogleProblem:    problem,
		GoogleClientPath: a.cloud.GoogleClientPath(),
		Accounts:         a.cloud.Accounts(),
		Launches:         slices.Clone(a.launches),
	}
	if a.upload != nil {
		upload := *a.upload
		state.Upload = &upload
	}
	return state
}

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

// PickFolder shows the folder picker; "" when cancelled.
func (a *App) PickFolder(title string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title})
}

// OpenDataFolder shows the app's settings folder in Explorer.
func (a *App) OpenDataFolder() error { return exec.Command("explorer.exe", a.dir).Start() }

// StartUpload begins copying folder to an account. Its progress and result
// arrive as State events.
func (a *App) StartUpload(account, folder string) error {
	a.mu.Lock()
	if a.cancelUpload != nil {
		a.mu.Unlock()
		return errors.New("an upload is already running")
	}
	ctx, cancel := context.WithCancel(a.work)
	a.cancelUpload = cancel
	upload := &Upload{Folder: folder, Account: account, RemotePath: prototypeFolder + filepath.Base(folder), Status: UploadRunning}
	a.upload = upload
	a.mu.Unlock()

	go func() {
		defer cancel()
		a.tray.Set(tray.Syncing)
		a.changed()
		job := cloud.Copy{
			Account:    account,
			Folder:     folder,
			RemotePath: upload.RemotePath,
			Previous:   "Split Sink/_previous/_prototype/" + time.Now().Format("2006-01-02 15.04.05"),
		}
		inUse, err := a.cloud.Upload(ctx, job, func(p cloud.Progress) {
			a.mu.Lock()
			upload.Progress = p
			a.mu.Unlock()
			a.changed()
		})
		if err == nil && len(inUse) > 0 {
			err = fmt.Errorf("in use, so not uploaded: %s", strings.Join(inUse, ", "))
		}
		a.finish(upload, err)
	}()
	return nil
}

func (a *App) finish(upload *Upload, err error) {
	icon := tray.Idle
	a.mu.Lock()
	switch {
	case err == nil:
		upload.Status = UploadDone
	case errors.Is(err, context.Canceled):
		upload.Status = UploadCancelled
	default:
		upload.Status, upload.Error = UploadFailed, err.Error()
		icon = tray.Attention
		slog.Error("upload failed", "folder", upload.Folder, "error", err)
	}
	a.cancelUpload = nil
	a.mu.Unlock()
	if a.work.Err() == nil { // not while quitting
		a.tray.Set(icon)
		a.changed()
	}
}

// CancelUpload stops the running upload. Files already copied stay.
func (a *App) CancelUpload() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelUpload != nil {
		a.cancelUpload()
	}
}
