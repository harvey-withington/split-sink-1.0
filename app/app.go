package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/shell"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
	"github.com/harvey-withington/split-sink-1.0/app/internal/tray"
)

// stateEvent carries a State to the window whenever something changes.
const stateEvent = "state"

// RequestKind is what the window is asked to show.
type RequestKind string

const (
	RequestSyncTo     RequestKind = "syncTo"     // ask where the folder Path goes
	RequestProject    RequestKind = "project"    // the project at Path
	RequestNotProject RequestKind = "notProject" // Sync now on a folder of no project
	RequestCopied     RequestKind = "copied"     // the project at Path is a copy
	RequestProblem    RequestKind = "problem"    // Detail says what went wrong
)

// Request comes from Explorer or the tray. Each has a new ID.
type Request struct {
	ID     int         `json:"id"`
	Kind   RequestKind `json:"kind"`
	Path   string      `json:"path"`
	Detail string      `json:"detail"`
}

// State is everything the window shows.
type State struct {
	GoogleReady      bool                   `json:"googleReady"`
	GoogleProblem    string                 `json:"googleProblem"`
	GoogleClientPath string                 `json:"googleClientPath"`
	Accounts         []string               `json:"accounts"`
	Projects         []syncer.Project       `json:"projects"`
	Paused           bool                   `json:"paused"`
	Features         map[shell.Feature]bool `json:"features"`
	Request          *Request               `json:"request"`
}

// App is bound to the frontend: each exported method is callable from it.
type App struct {
	cloud  *cloud.Cloud
	syncer *syncer.Syncer
	shell  *shell.Shell
	dir    string
	first  launch.Intent
	tray   *tray.Tray

	// ctx is Wails' and is set once, in startup. Work runs under work, which
	// ends when the app quits.
	ctx     context.Context
	work    context.Context
	stop    context.CancelFunc
	started chan struct{}
	synced  chan struct{} // closed when the syncer has stopped

	mu           sync.Mutex
	request      *Request
	cancelSignIn context.CancelFunc
}

// NewApp makes the app for a first launch. It must have no effects: a second
// launch gets this far too, before Wails hands it to the running app.
func NewApp(accounts *cloud.Cloud, dir string, first launch.Intent) (*App, error) {
	a := &App{cloud: accounts, dir: dir, first: first, started: make(chan struct{}), synced: make(chan struct{})}
	a.work, a.stop = context.WithCancel(context.Background())
	var err error
	if a.shell, err = shell.Open(); err != nil {
		return nil, err
	}
	a.syncer, err = syncer.Open(dir, accounts, a.changed)
	return a, err
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.tray = tray.Start(tray.Actions{
		Open:        a.show,
		OpenProject: func(root string) { a.ask(RequestProject, root, "") },
		SyncAll:     a.syncer.SyncAll,
		TogglePause: func() { a.syncer.SetPaused(!a.syncer.Paused()) },
		Quit:        func() { runtime.Quit(ctx) },
	})
	close(a.started)
	go func() {
		a.syncer.Run(a.work)
		close(a.synced)
	}()
	a.handle(a.first)
}

func (a *App) shutdown(context.Context) {
	a.stop()
	<-a.synced // git and uploads have let go of the project
	a.tray.Stop()
}

// launched handles a second launch, which may come before startup is done.
func (a *App) launched(in launch.Intent) {
	go func() {
		<-a.started
		a.handle(in)
	}()
}

func (a *App) handle(in launch.Intent) {
	slog.Info("launch", "action", in.Action, "path", in.Path)
	switch in.Action {
	case launch.ActionOpen:
		a.show()
	case launch.ActionSyncTo:
		a.ask(RequestSyncTo, in.Path, "")
	case launch.ActionSyncNow:
		a.syncFolder(in.Path)
	}
}

// syncFolder syncs the project that path is in. The window stays as it is,
// unless there is something to ask.
func (a *App) syncFolder(path string) {
	root, err := project.FindRoot(path)
	if errors.Is(err, project.ErrNotProject) {
		a.ask(RequestNotProject, path, "")
		return
	}
	if err == nil {
		err = a.syncer.Add(root)
	}
	switch {
	case err == nil:
		a.syncer.Sync(root)
	case a.syncer.CopyOf(root) != "":
		a.ask(RequestCopied, root, a.syncer.CopyOf(root))
	default:
		slog.Error("sync now", "path", path, "error", err)
		a.ask(RequestProblem, path, err.Error())
	}
}

// ask brings up the window to show something.
func (a *App) ask(kind RequestKind, path, detail string) {
	a.mu.Lock()
	id := 1
	if a.request != nil {
		id = a.request.ID + 1
	}
	a.request = &Request{ID: id, Kind: kind, Path: path, Detail: detail}
	a.mu.Unlock()
	a.changed()
	a.show()
}

func (a *App) show() {
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}

// changed tells the window and the tray. Nothing is shown any more once the
// app is quitting.
func (a *App) changed() {
	if a.work.Err() != nil {
		return
	}
	state := a.State()
	a.tray.Show(trayView(state))
	runtime.EventsEmit(a.ctx, stateEvent, state)
}

func trayView(state State) tray.View {
	view := tray.View{Paused: state.Paused}
	projects := slices.Clone(state.Projects)
	slices.SortStableFunc(projects, func(x, y syncer.Project) int { return y.LastSync.Compare(x.LastSync) })
	for _, p := range projects {
		view.Recent = append(view.Recent, tray.Project{Root: p.Root, Name: p.Name})
		switch {
		case p.Status == syncer.Syncing:
			view.State = tray.Syncing
		case p.Status == syncer.Failed && view.State == tray.Idle:
			view.State = tray.Attention
		}
	}
	return view
}

// State is what the window shows now.
func (a *App) State() State {
	_, err := a.cloud.GoogleClient()
	state := State{
		GoogleReady:      err == nil,
		GoogleClientPath: a.cloud.GoogleClientPath(),
		Accounts:         a.cloud.Accounts(),
		Projects:         a.syncer.Projects(),
		Paused:           a.syncer.Paused(),
		Features:         map[shell.Feature]bool{},
	}
	if err != nil && !errors.Is(err, cloud.ErrNoGoogleClient) {
		state.GoogleProblem = err.Error()
	}
	for _, f := range []shell.Feature{shell.ExplorerMenu, shell.StartWithWindows} {
		state.Features[f] = a.shell.On(f)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	state.Request = a.request
	return state
}
