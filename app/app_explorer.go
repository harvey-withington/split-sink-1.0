package main

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/launch"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

// This is the app without its window: what Explorer's menu does, answered in
// notifications. Windows draws those, so their strings live here and not in
// the frontend's locales. The window opens only when there is something to ask.

// handle does what a launch asks for.
func (a *App) handle(in launch.Intent) {
	slog.Info("launch", "action", in.Action, "path", in.Path, "dest", in.Dest)
	switch in.Action {
	case launch.ActionOpen:
		a.show()
	case launch.ActionSyncTo:
		a.ask(RequestSyncTo, in.Path, "")
	case launch.ActionAddProject:
		a.makeProject(in.Path)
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
		a.notify(in.Path, err.Error(), true)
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
		a.syncer.Sync(root, "")
	case launch.ActionSendTo:
		message, err := a.sendTo(root, in.Path, in.Dest)
		if err != nil {
			message = err.Error()
		}
		a.notify(filepath.Base(in.Path), message, err != nil)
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
		toGit:           "Goes to git again, with the rest of the project.",
		project.Nowhere: "Stays on this PC only.",
		project.Cloud:   fmt.Sprintf("Goes to Google Drive (%s). Choose Sync now when you are ready.", account),
	}[info.To]
	switch {
	case info.To == toGit && len(info.Large) > 0:
		message += fmt.Sprintf(" It has files over 100 MB, which GitHub doesn't accept: %d.", len(info.Large))
	case info.To == project.Nowhere && info.Tracked > 0:
		message += fmt.Sprintf(" Files still in git: %d. To take them out, choose Open in Split Sink.", info.Tracked)
	}
	return message, nil
}

func (a *App) makeProject(folder string) {
	root, err := a.AddProject(folder)
	switch {
	case err == nil && root == folder:
		a.notify(filepath.Base(root), "Is now a project. Right-click the folders in it to choose where they go.", false)
	case err == nil:
		a.notify(filepath.Base(folder), "Is already in the project "+root+".", false)
	case a.syncer.CopyOf(root) != "":
		a.ask(RequestCopied, root, a.syncer.CopyOf(root))
	default:
		a.notify(filepath.Base(folder), err.Error(), true)
	}
}

// finished tells of a sync that was started from Explorer.
func (a *App) finished(p syncer.Project) {
	a.mu.Lock()
	asked := a.announce[p.Root]
	delete(a.announce, p.Root)
	a.mu.Unlock()
	if asked {
		message, problem := result(p)
		a.notify(p.Name, message, problem)
	}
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
