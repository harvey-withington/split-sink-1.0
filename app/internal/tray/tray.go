// Package tray is Split Sink's icon in the Windows notification area.
package tray

import (
	"runtime"

	"github.com/energye/systray"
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
	textOpen = "Open Split Sink"
	textQuit = "Quit"
)

var tooltips = map[State]string{
	Idle:      "Split Sink",
	Syncing:   "Split Sink: syncing",
	Attention: "Split Sink: needs attention",
}

// Actions is what the menu can do.
type Actions struct {
	Open func()
	Quit func()
}

// Tray is a running tray icon.
type Tray struct{ ready chan struct{} }

// Start shows the icon. Its message loop runs on a thread of its own, beside
// the window's.
func Start(actions Actions) *Tray {
	t := &Tray{ready: make(chan struct{})}
	go func() {
		// Windows delivers messages to the thread that made the icon.
		runtime.LockOSThread()
		systray.Run(func() {
			build(actions)
			close(t.ready)
		}, func() {})
	}()
	return t
}

// Set changes the icon and tooltip to match state.
func (t *Tray) Set(state State) {
	<-t.ready
	systray.SetIcon(ico(draw(state)))
	systray.SetTooltip(tooltips[state])
}

// Stop removes the icon.
func (t *Tray) Stop() {
	<-t.ready
	systray.Quit()
}

func build(actions Actions) {
	systray.SetIcon(ico(draw(Idle)))
	systray.SetTooltip(tooltips[Idle])

	// Actions run off the message loop, which they would otherwise block.
	open := func(systray.IMenu) { go actions.Open() }
	systray.SetOnClick(open)
	systray.SetOnDClick(open)
	// The library doesn't reliably open the menu by itself in a windowed app.
	systray.SetOnRClick(func(menu systray.IMenu) { _ = menu.ShowMenu() })

	systray.AddMenuItem(textOpen, "").Click(func() { go actions.Open() })
	systray.AddSeparator()
	systray.AddMenuItem(textQuit, "").Click(func() { go actions.Quit() })
}
