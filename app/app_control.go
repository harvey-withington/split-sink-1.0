package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/settings"
	"github.com/harvey-withington/split-sink-1.0/app/internal/suggest"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// This is what other programs can ask, and which kind of program may. See
// docs/decisions/0004-control-channel.md.

// ClientState is what other programs see: no paths of the app's own files, and
// accounts without the place they are in.
type ClientState struct {
	Version  string           `json:"version"`
	Paused   bool             `json:"paused"`
	Accounts []ClientAccount  `json:"accounts"`
	Projects []syncer.Project `json:"projects"`
}

// ClientAccount is an account by nickname, with its service in words.
type ClientAccount struct {
	Name    string `json:"name"`
	Service string `json:"service"`
}

type controller struct{ app *App }

func (c controller) Welcome(client control.Client) (control.Welcome, error) {
	if err := c.allowed(client); err != nil {
		return control.Welcome{}, err
	}
	slog.Info("client", "kind", client.Kind, "name", client.Name)
	return control.Welcome{Title: instance.Title(), Version: version}, nil
}

// allowed is asked again for every request, as the user can switch AI access
// off at any time.
func (c controller) allowed(client control.Client) error {
	switch client.Kind {
	case control.KindAI:
		if !c.app.settings.Get().AIAccess {
			return control.Refuse(control.ReasonAIOff, "AI access is off in "+instance.Title()+". The user can switch it on in Settings, under General.")
		}
		return nil
	case control.KindCommandLine, control.KindEditor:
		return nil
	}
	return control.Refuse(control.ReasonNotAllowed, "unknown kind of program")
}

func (c controller) State(client control.Client) (any, error) {
	if err := c.allowed(client); err != nil {
		return nil, err
	}
	a := c.app
	return ClientState{Version: version, Paused: a.syncer.Paused(), Accounts: clientAccounts(a.cloud.Accounts()), Projects: withoutLogins(a.syncer.Projects()...)}, nil
}

func clientAccounts(accounts []cloud.Account) []ClientAccount {
	out := []ClientAccount{}
	for _, account := range accounts {
		out = append(out, ClientAccount{Name: account.Name, Service: account.Service})
	}
	return out
}

// withoutLogins takes user names and passwords out of the addresses in git's
// messages.
func withoutLogins(projects ...syncer.Project) []syncer.Project {
	for i, p := range projects {
		p.Problems = slices.Clone(p.Problems)
		for j := range p.Problems {
			p.Problems[j].Detail = login.ReplaceAllString(p.Problems[j].Detail, "://")
		}
		projects[i] = p
	}
	return projects
}

// request holds the parameters of every method. Each uses those it needs.
type request struct {
	Root        string               `json:"root"`
	Folder      string               `json:"folder"`
	Path        string               `json:"path"`
	Note        string               `json:"note"`
	Paths       []string             `json:"paths"`
	Keep        conflict.Choice      `json:"keep"`
	Answer      syncer.Answer        `json:"answer"`
	Paused      bool                 `json:"paused"`
	Choice      Choice               `json:"choice"`
	Suggestions []suggest.Suggestion `json:"suggestions"`
}

type method struct {
	// decides is for what only the user may decide. An editor passes on what
	// the user clicked there; an AI or a script can't.
	decides bool
	// anywhere is for methods that don't need Root to be on the list.
	anywhere bool
	call     func(a *App, ctx context.Context, client control.Client, r request) (any, error)
}

type done struct{}

// methods is everything there is.
var methods = map[string]method{
	"state": {anywhere: true, call: func(a *App, _ context.Context, client control.Client, _ request) (any, error) {
		return controller{a}.State(client)
	}},
	"find": {anywhere: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		return a.findListed(r.Folder)
	}},
	"changes": {call: func(a *App, ctx context.Context, _ control.Client, r request) (any, error) {
		changes, err := a.syncer.Changes(ctx, r.Root)
		changes.Online = login.ReplaceAllString(changes.Online, "://")
		return changes, err
	}},
	"sync": {call: func(a *App, ctx context.Context, client control.Client, r request) (any, error) {
		p, err := a.syncAndWait(ctx, r.Root, r.Note, byOf(client))
		return withoutLogins(p)[0], err
	}},
	"suggest": {call: func(a *App, _ context.Context, client control.Client, r request) (any, error) {
		return done{}, a.suggestFor(r.Root, client, r.Suggestions)
	}},
	"show": {anywhere: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		return done{}, a.showFor(r.Root)
	}},

	"add": {decides: true, anywhere: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		return a.AddProject(r.Folder)
	}},
	"subfolders": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		return a.Subfolders(r.Root, r.Path)
	}},
	"route": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		r.Choice.Root = r.Root
		return done{}, a.Route(r.Choice)
	}},
	"inspect": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		return a.Inspect(r.Folder, r.Root)
	}},
	"resolve": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		a.Resolve(r.Root, r.Path, r.Paths, r.Keep)
		return done{}, nil
	}},
	"settle": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		a.Settle(r.Root, r.Path, r.Answer)
		return done{}, nil
	}},
	"repair": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		return done{}, a.Repair(r.Root)
	}},
	"forget": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		return done{}, a.Forget(r.Root)
	}},
	"recheck": {decides: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		a.Recheck(r.Root)
		return done{}, nil
	}},
	"pause": {decides: true, anywhere: true, call: func(a *App, _ context.Context, _ control.Client, r request) (any, error) {
		a.SetPaused(r.Paused)
		return done{}, nil
	}},
}

func (c controller) Call(ctx context.Context, client control.Client, name string, params json.RawMessage) (any, error) {
	if err := c.allowed(client); err != nil {
		return nil, err
	}
	m, found := methods[name]
	if !found {
		return nil, control.Refuse(control.ReasonNotAllowed, fmt.Sprintf("Split Sink doesn't know %q", name))
	}
	if m.decides && client.Kind != control.KindEditor {
		return nil, control.Refuse(control.ReasonNotAllowed, "only the user can do that, in Split Sink's window")
	}
	var r request
	if len(params) > 0 {
		if err := json.Unmarshal(params, &r); err != nil {
			return nil, err
		}
	}
	if !m.anywhere && !c.app.syncer.Knows(r.Root) {
		return nil, control.Refuse(control.ReasonNotAllowed, r.Root+" isn't a project on Split Sink's list")
	}
	return m.call(c.app, ctx, client, r)
}

// byOf is how the window names a client that started something.
func byOf(client control.Client) string {
	name := strings.TrimSpace(client.Name)
	if name == "" {
		name = string(client.Kind)
	}
	return string([]rune(name)[:min(40, len([]rune(name)))])
}

// Found is where a folder belongs. Root is "" if it is in no project, and
// Listed says whether the app syncs that. Elsewhere is for a test build: the
// everyday app syncs it, so this one can't.
type Found struct {
	Root      string `json:"root"`
	Listed    bool   `json:"listed"`
	Elsewhere bool   `json:"elsewhere,omitempty"`
}

func (a *App) findListed(folder string) (Found, error) {
	if !filepath.IsAbs(folder) {
		return Found{}, errors.New("give the full path of a folder")
	}
	// One that lost its .split-sink is still on the list.
	for at := filepath.Clean(folder); ; at = filepath.Dir(at) {
		if a.syncer.Knows(at) {
			return Found{Root: a.syncer.Listed(at), Listed: true}, nil
		}
		if filepath.Dir(at) == at {
			break
		}
	}
	root, err := project.FindRoot(folder)
	if errors.Is(err, project.ErrNotProject) {
		return Found{}, nil
	}
	if err != nil {
		return Found{}, err
	}
	return Found{Root: root, Elsewhere: a.syncer.IsElsewhere(root)}, nil
}

// syncAndWait syncs a project and returns how that went. When syncing is
// paused, it stays in the queue and this doesn't wait.
func (a *App) syncAndWait(ctx context.Context, root, note, by string) (syncer.Project, error) {
	changes, stop := a.listen()
	defer stop()
	a.syncer.Sync(root, note, by)
	for {
		projects := a.syncer.Projects()
		i := slices.IndexFunc(projects, func(p syncer.Project) bool { return strings.EqualFold(p.Root, a.syncer.Listed(root)) })
		if i < 0 {
			return syncer.Project{}, errors.New("the project was removed from the list")
		}
		busy := projects[i].Status == syncer.Queued || projects[i].Status == syncer.Syncing
		if !busy || a.syncer.Paused() {
			return projects[i], nil
		}
		select {
		case <-ctx.Done():
			return projects[i], ctx.Err()
		case <-a.work.Done():
			return projects[i], errors.New("Split Sink is quitting")
		case <-changes:
		}
	}
}

// listen returns a channel that gets something after every change.
func (a *App) listen() (changes <-chan struct{}, stop func()) {
	wake := make(chan struct{}, 1)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.listeners[wake] = true
	return wake, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.listeners, wake)
	}
}

// suggestFor takes suggestions from another program, for the user to accept.
func (a *App) suggestFor(root string, client control.Client, added []suggest.Suggestion) error {
	p, err := project.Load(root)
	if err != nil {
		return err
	}
	accounts := []string{}
	for _, account := range a.cloud.Accounts() {
		accounts = append(accounts, account.Name)
	}
	clean := make([]suggest.Suggestion, 0, len(added))
	for _, s := range added {
		if s.To == project.Cloud && !slices.Contains(accounts, s.Account) {
			return fmt.Errorf("there is no account %q here; the accounts are: %s", s.Account, strings.Join(accounts, ", "))
		}
		dir := filepath.Join(root, filepath.FromSlash(s.Path))
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fmt.Errorf("%s isn't a folder in this project", s.Path)
		}
		rel, err := p.Rel(dir)
		if err != nil {
			return err
		}
		if s.To != toGit {
			if err := p.SetRoute(rel, s.To, s.Account); err != nil { // only tried: p isn't saved
				return err
			}
		}
		clean = append(clean, suggest.Suggestion{Path: rel, To: s.To, Account: s.Account, Why: suggest.Program, By: byOf(client), Reason: s.Reason})
	}
	a.suggestions.put(a.syncer.Listed(root), clean)
	a.changed()
	return nil
}

func (a *App) showFor(root string) error {
	if root == "" {
		a.show()
		return nil
	}
	if !a.syncer.Knows(root) {
		return errors.New(root + " isn't a project on Split Sink's list")
	}
	a.ask(RequestProject, a.syncer.Listed(root), "")
	return nil
}

// SetAIAccess lets AI tools see projects and start a sync, or stops that.
func (a *App) SetAIAccess(on bool) error {
	if err := a.settings.Change(func(v *settings.Values) { v.AIAccess = on }); err != nil {
		return err
	}
	a.changed()
	return nil
}

// commandLine is the program for AI tools and scripts, beside the app; "" if it
// isn't there.
func commandLine() string {
	path := filepath.Join(appFolder(), instance.CommandLine)
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// appFolder is where the app is, with what comes with it.
func appFolder() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// serve lets other programs in until the app quits.
func (a *App) serve() {
	listener, err := control.Listen(instance.ID(a.dir))
	if err != nil {
		slog.Error("control channel", "error", err) // the app itself works without
		return
	}
	if err := a.control.Serve(a.work, listener); err != nil {
		slog.Error("control channel", "error", err)
	}
}
