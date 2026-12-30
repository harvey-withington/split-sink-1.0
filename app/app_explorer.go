package main

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// This is what Explorer's menu does. Each choice brings the window to the front
// at what it is about, with a message. The end of a sync is also told in a
// notification, as the window may be behind others by then. These strings are
// made here, not in the frontend's locales.

// handle does what a launch asks for.
func (a *App) handle(in launch.Intent) {
	slog.Info("launch", "action", in.Action, "path", in.Path, "dest", in.Dest)
	switch in.Action {
	case launch.ActionOpen:
		a.show()
	case launch.ActionSyncTo:
		a.ask(RequestSyncTo, in.Path, "")
	case launch.ActionAddProject:
		a.addProject(in.Path)
	case launch.ActionSendTo, launch.ActionSyncNow, launch.ActionOpenProject:
		if root, ok := a.projectOf(in); ok {
			a.handleIn(root, in)
		}
	}
}

// projectOf finds the project a launch is about, or asks what to do instead.
func (a *App) projectOf(in launch.Intent) (string, bool) {
	root, err := project.FindRoot(in.Path)
	if errors.Is(err, project.ErrNotProject) {
		kind := RequestNotProject
		if in.Action == launch.ActionSendTo {
			kind = RequestSyncTo // it also asks which folder is the project
		}
		a.ask(kind, in.Path, "")
		return "", false
	}
	if err == nil {
		err = a.syncer.Add(root)
	}
	if err == nil {
		return root, true
	}
	if other := a.syncer.CopyOf(root); other != "" {
		a.ask(RequestCopied, root, other)
	} else {
		a.ask(RequestProblem, "", in.Path+": "+err.Error())
	}
	return "", false
}

func (a *App) handleIn(root string, in launch.Intent) {
	switch in.Action {
	case launch.ActionOpenProject:
		a.ask(RequestProject, root, "")
	case launch.ActionSyncNow:
		a.mu.Lock()
		a.announce[root] = true
		a.mu.Unlock()
		a.syncer.Sync(root, "", "")
		a.ask(RequestProject, root, "")
	case launch.ActionSendTo:
		kind := RequestProject
		message, err := a.sendTo(root, in.Path, in.Dest)
		if err != nil {
			kind, message = RequestProblem, err.Error()
		}
		a.ask(kind, root, filepath.Base(in.Path)+": "+message)
	}
}

// sendTo gives a folder its destination and says what comes next.
func (a *App) sendTo(root, folder, dest string) (string, error) {
	path, err := project.New(root).Rel(folder)
	if err != nil {
		return "", err
	}
	to, account, _ := strings.Cut(dest, ":")
	if err := a.Route(Choice{Root: root, Path: path, To: project.Destination(to), Account: account}); err != nil {
		return "", err
	}
	info, err := a.Inspect(folder, root)
	if err != nil {
		return "", err
	}
	message := map[project.Destination]string{
		toGit:           "goes to git again, with the rest of the project.",
		project.Nowhere: "stays on this PC only.",
		project.Cloud:   fmt.Sprintf("goes to %s when you click Sync.", a.cloud.Label(account)),
	}[info.To]
	switch {
	case info.To == toGit && len(info.Large) > 0:
		message += fmt.Sprintf(" It has files over 100 MB, which GitHub and most other git hosts don't accept: %d.", len(info.Large))
	case info.To == project.Nowhere && info.Tracked > 0:
		message += fmt.Sprintf(" Files still in git: %d. To take them out, choose Take out of git….", info.Tracked)
	}
	return message, nil
}

// addProject asks what the folder becomes, unless it is in a project already.
func (a *App) addProject(folder string) {
	root, err := project.FindRoot(folder)
	switch {
	case errors.Is(err, project.ErrNotProject):
		a.ask(RequestAdd, folder, "")
	case err == nil && root != folder:
		a.inProject(launch.Intent{Action: launch.ActionOpenProject, Path: folder}, filepath.Base(folder)+" is already in the project "+root+".")
	default:
		a.inProject(launch.Intent{Action: launch.ActionOpenProject, Path: folder}, "")
	}
}

// inProject shows the project a launch is about, with a message.
func (a *App) inProject(in launch.Intent, message string) {
	if root, ok := a.projectOf(in); ok {
		a.ask(RequestProject, root, message)
	}
}

// finished tells of a sync that was started from Explorer.
func (a *App) finished(p syncer.Project) {
	a.mu.Lock()
	asked := a.announce[p.Root]
	delete(a.announce, p.Root)
	a.mu.Unlock()
	for _, problem := range problemsOf(p) {
		slog.Warn("sync problem", "project", p.Name, "problem", problem)
	}
	if asked {
		message, problem := result(p)
		a.notify(p.Name, message, problem)
	}
}

// login is a user name or password in an address, which mustn't be logged.
var login = regexp.MustCompile(`://[^/@\s]+@`)

// problemsOf lists for the log what kept p from being synced.
func problemsOf(p syncer.Project) []string {
	var out []string
	add := func(where string, problem syncer.Problem) {
		out = append(out, strings.TrimSpace(where+" "+string(problem.Code)+": "+login.ReplaceAllString(problem.Detail, "://")))
	}
	for _, problem := range p.Problems {
		add("", problem)
	}
	for _, f := range p.Folders {
		if f.Problem != nil {
			add(f.Path, *f.Problem)
		}
	}
	return out
}

func result(p syncer.Project) (message string, problem bool) {
	switch p.Status {
	case syncer.Failed:
		return "Couldn't sync everything. Open Split Sink to see why.", true
	case syncer.Asking:
		return "Synced, except for changes that you have to choose between. Open Split Sink to do that.", true
	case syncer.WillRetry:
		return "Synced, except for files that are in use. They are tried again next time.", false
	}
	return "Up to date.", false
}

func (a *App) notify(title, text string, problem bool) {
	slog.Info("notification", "title", title, "text", text)
	if err := a.tray.Notify(title, text, problem); err != nil {
		slog.Error("notification", "error", err)
	}
}
