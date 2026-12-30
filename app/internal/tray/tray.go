// Package tray is Split Sink's icon in the Windows notification area.
package tray

import (
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/energye/systray"

	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
)

// State is what the icon shows.
type State int

const (
	Idle State = iota
	Syncing
	Attention
)

// The tray's text. Windows draws this menu, so the strings live here and not
// in the frontend's locales.
const (
	textNoProjects = "No projects yet"
	textSyncAll    = "Sync all now"
	textPause      = "Pause"
	textResume     = "Resume"
	textQuit       = "Quit"
)

// recentCount is how many projects the menu lists.
const recentCount = 5

var tooltips = map[State]string{
	Idle:      instance.Title(),
	Syncing:   instance.Title() + ": syncing",
	Attention: instance.Title() + ": needs attention",
}

// Actions is what the menu can do.
type Actions struct {
	Open        func()
	OpenProject func(root string)
	SyncAll     func()
	TogglePause func()
	Quit        func()
}

// Project is a project in the menu.
type Project struct{ Root, Name string }

// View is what the tray shows.
type View struct {
	State  State
	Paused bool
	// Recent is the projects to list. Those that don't fit are left out.
	Recent []Project
}

// Tray is a running tray icon.
type Tray struct {
	ready chan struct{}

	mu      sync.Mutex
	shown   View
	recent  []*systray.MenuItem
	syncAll *systray.MenuItem
	pause   *systray.MenuItem
}

// Start shows the icon. Its message loop runs on a thread of its own, beside
// the window's.
func Start(actions Actions) *Tray {
	t := &Tray{ready: make(chan struct{})}
	go func() {
		// Windows delivers messages to the thread that made the icon.
		runtime.LockOSThread()
		systray.Run(func() {
			t.build(actions)
			close(t.ready)
		}, func() {})
	}()
	return t
}

// Show changes whatever in the tray differs from view.
func (t *Tray) Show(view View) {
	<-t.ready
	view.Recent = slices.Clone(view.Recent[:min(len(view.Recent), recentCount)])
	t.mu.Lock()
	defer t.mu.Unlock()
	if view.State != t.shown.State {
		systray.SetIcon(iconFor(view.State))
		systray.SetTooltip(tooltips[view.State])
	}
	if view.Paused != t.shown.Paused {
		title := textPause
		if view.Paused {
			title = textResume
		}
		t.pause.SetTitle(title)
	}
	if !slices.Equal(view.Recent, t.shown.Recent) {
		t.showRecent(view.Recent)
	}
	t.shown = view
}

func (t *Tray) showRecent(projects []Project) {
	for i, item := range t.recent {
		switch {
		case i < len(projects):
			// Windows underlines the letter after a single &.
			item.SetTitle(strings.ReplaceAll(projects[i].Name, "&", "&&"))
			item.Enable()
			item.Show()
		case i == 0:
			item.SetTitle(textNoProjects)
			item.Disable()
		default:
			item.Hide()
		}
	}
	if len(projects) > 0 {
		t.syncAll.Enable()
	} else {
		t.syncAll.Disable()
	}
}

// Stop removes the icon.
func (t *Tray) Stop() {
	<-t.ready
	systray.Quit()
}

func (t *Tray) build(actions Actions) {
	systray.SetIcon(iconFor(Idle))
	systray.SetTooltip(tooltips[Idle])

	// Actions run off the message loop, which they would otherwise block.
	open := func(systray.IMenu) { go actions.Open() }
	systray.SetOnClick(open)
	systray.SetOnDClick(open)
	// The library doesn't reliably open the menu by itself in a windowed app.
	systray.SetOnRClick(func(menu systray.IMenu) { _ = menu.ShowMenu() })

	for i := range recentCount {
		item := systray.AddMenuItem(textNoProjects, "")
		item.Click(func() {
			go func() {
				if root := t.recentRoot(i); root != "" {
					actions.OpenProject(root)
				}
			}()
		})
		t.recent = append(t.recent, item)
	}
	systray.AddSeparator()
	t.syncAll = systray.AddMenuItem(textSyncAll, "")
	t.syncAll.Click(func() { go actions.SyncAll() })
	t.pause = systray.AddMenuItem(textPause, "")
	t.pause.Click(func() { go actions.TogglePause() })
	systray.AddMenuItem("Open "+instance.Title(), "").Click(func() { go actions.Open() })
	systray.AddMenuItem(textQuit, "").Click(func() { go actions.Quit() })
	t.showRecent(nil)
}

func (t *Tray) recentRoot(i int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i >= len(t.shown.Recent) {
		return ""
	}
	return t.shown.Recent[i].Root
}
