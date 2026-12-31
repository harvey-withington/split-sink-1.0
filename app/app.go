package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
	"github.com/harvey-withington/split-sink-1.0/app/internal/services"
	"github.com/harvey-withington/split-sink-1.0/app/internal/settings"
	"github.com/harvey-withington/split-sink-1.0/app/internal/shell"
	"github.com/harvey-withington/split-sink-1.0/app/internal/suggest"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
	"github.com/harvey-withington/split-sink-1.0/app/internal/tray"
)

// stateEvent carries a State to the window whenever something changes.
const stateEvent = "state"

// RequestKind is what the window is asked to show.
type RequestKind string

const (
	RequestSyncTo     RequestKind = "syncTo"     // ask where the folder Path goes
	RequestProject    RequestKind = "project"    // the project at Path; Detail says what was done
	RequestAdd        RequestKind = "add"        // add the folder Path as a project
	RequestNotProject RequestKind = "notProject" // Path is in no project
	RequestCopied     RequestKind = "copied"     // the project at Path is a copy
	RequestProblem    RequestKind = "problem"    // Detail says what went wrong, in the project at Path if any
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
	Version          string                 `json:"version"`
	GoogleReady      bool                   `json:"googleReady"`
	GoogleBuiltIn    bool                   `json:"googleBuiltIn"`
	GoogleProblem    string                 `json:"googleProblem"`
	GoogleClientPath string                 `json:"googleClientPath"`
	Accounts         []cloud.Account        `json:"accounts"`
	Projects         []syncer.Project       `json:"projects"`
	Paused           bool                   `json:"paused"`
	Features         map[shell.Feature]bool `json:"features"`
	Request          *Request               `json:"request"`
	// Suggestions are for the user to accept or dismiss, by project root.
	Suggestions map[string][]suggest.Suggestion `json:"suggestions"`
	AIAccess    bool                            `json:"aiAccess"`
	// CommandLine is the program that AI tools start; "" if it is missing.
	CommandLine string `json:"commandLine"`
}

// App is bound to the frontend: each exported method is callable from it.
type App struct {
	cloud  *cloud.Cloud
	syncer *syncer.Syncer
	shell  *shell.Shell
	dir    string
	first  launch.Intent
	quiet  bool // a test, with no window or tray
	tray   *tray.Tray

	settings    *settings.Settings
	control     *control.Server
	suggestions suggestions
	services    *services.Catalog

	// ctx is Wails' and is set once, in startup. Work runs under work, which
	// ends when the app quits.
	ctx     context.Context
	work    context.Context
	stop    context.CancelFunc
	started chan struct{}
	synced  chan struct{} // closed when the syncer has stopped

	mu           sync.Mutex
	request      *Request
	announce     map[string]bool // roots whose next result is a notification
	listeners    map[chan struct{}]bool
	cancelSignIn context.CancelFunc
	cancelClone  context.CancelFunc
	cancelOnline context.CancelFunc
}

// NewApp makes the app for a first launch. It must have no effects: a second
// launch gets this far too, before Wails hands it to the running app.
func NewApp(accounts *cloud.Cloud, dir string, first launch.Intent) (*App, error) {
	a := &App{cloud: accounts, dir: dir, first: first, started: make(chan struct{}), synced: make(chan struct{}), announce: map[string]bool{}, listeners: map[chan struct{}]bool{}}
	a.control = control.NewServer(controller{a})
	a.work, a.stop = context.WithCancel(context.Background())
	var err error
	if a.settings, err = settings.Open(dir); err != nil {
		return nil, err
	}
	if a.services, err = services.New(); err != nil {
		return nil, err
	}
	if a.shell, err = shell.Open(); err != nil {
		return nil, err
	}
	if a.syncer, err = syncer.Open(dir, accounts, a.changed); err != nil {
		return nil, err
	}
	a.syncer.Finished = a.finished
	if !instance.IsEveryday() {
		a.syncer.Elsewhere = func() ([]string, error) {
			dir, err := instance.EverydayDataDir()
			if err != nil {
				return nil, err
			}
			return syncer.Listed(dir)
		}
	}
	return a, nil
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
	if err := onQuitCommand(instance.ID(a.dir), func() { runtime.Quit(ctx) }); err != nil {
		slog.Error("quit command", "error", err)
	}
	close(a.started)
	go a.serve()
	a.refreshMenu()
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

// show brings the window in front of all others. Windows can refuse to let an
// app do that, except by being on top of everything, so it is for a moment.
func (a *App) show() {
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

// changed tells the window and the tray. Nothing is shown any more once the
// app is quitting.
func (a *App) changed() {
	if a.work.Err() != nil {
		return
	}
	if !a.quiet {
		state := a.State()
		a.tray.Show(trayView(state))
		runtime.EventsEmit(a.ctx, stateEvent, state)
	}
	a.control.Changed()
	a.mu.Lock()
	defer a.mu.Unlock()
	for wake := range a.listeners {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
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
		case (p.Status == syncer.Failed || p.Status == syncer.Asking) && view.State == tray.Idle:
			view.State = tray.Attention
		}
	}
	return view
}

// State is what the window shows now.
func (a *App) State() State {
	client, err := a.cloud.GoogleClient()
	state := State{
		Version:          version,
		GoogleReady:      err == nil,
		GoogleBuiltIn:    client.BuiltIn,
		GoogleClientPath: a.cloud.GoogleClientPath(),
		Accounts:         a.cloud.Accounts(),
		Projects:         a.syncer.Projects(),
		Paused:           a.syncer.Paused(),
		Features:         map[shell.Feature]bool{},
		AIAccess:         a.settings.Get().AIAccess,
		CommandLine:      commandLine(),
	}
	state.Suggestions = a.suggestions.open(state.Projects)
	if err != nil && !errors.Is(err, cloud.ErrNoGoogleClient) {
		state.GoogleProblem = err.Error()
	}
	for _, f := range shell.Features {
		state.Features[f] = a.shell.On(f)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	state.Request = a.request
	return state
}
