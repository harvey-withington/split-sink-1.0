package main

import (
	"fmt"
	"strings"
	"time"
)

// These texts are for a terminal and for AI tools, so they are in English and
// not in the frontend's locales.

const listed = 50 // how many files are named before the rest is only counted

var statusText = map[string]string{
	"idle":      "not checked since Split Sink started",
	"queued":    "waiting to sync",
	"syncing":   "syncing",
	"synced":    "up to date",
	"willRetry": "synced, except for files that are in use; the next sync tries them again",
	"asking":    "waiting for the user to choose",
	"failed":    "not everything was synced",
}

var gitText = map[string]string{
	"missing": "Git isn't installed, so only folders with a destination of their own are synced.",
	"none":    "The project isn't in git, so files without a destination of their own aren't synced.",
	"local":   "Git: saved on this PC only, as the project has no online copy.",
	"online":  "Git: saved, with an online copy.",
}

var problemText = map[string]string{
	"projectMissing": "its .split-sink folder is gone; the user can repair the project or remove it in Split Sink",
	"projectGone":    "the project folder isn't there any more",
	"newerVersion":   "a newer Split Sink set this project up; the user has to update the app",
	"folderMissing":  "the folder is gone from this PC; the user has to say whether it was deleted or moved",
	"signIn":         "the account has to sign in again, in Split Sink's Settings",
	"noGoogleClient": "Google Drive isn't set up on this PC",
	"placeGone":      "the drive or share these files go to isn't connected; nothing was changed",
	"recipe":         "the account's recipe is missing or has changed; the user has to look at it in Split Sink's Settings",
	"noIdentity":     "git doesn't know the user's name and email address yet",
	"notInDrive":     "the folder can't be found in the account's storage",
}

func (p problem) String() string {
	if text := problemText[p.Code]; text != "" {
		return text
	}
	return p.Detail
}

func destination(f folder) string {
	switch f.To {
	case "cloud":
		return "account " + f.Account
	case "nowhere":
		return "nowhere, kept on this PC only"
	}
	return "git"
}

// describe says how a project is doing and what it needs from the user.
func describe(p project) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("%s (%s)", p.Name, p.Root)
	line("Status: %s", statusText[p.Status])
	if p.LastSync.IsZero() {
		line("Never fully synced from this PC.")
	} else {
		line("Last fully synced: %s", p.LastSync.Local().Format(time.DateTime))
	}
	if text := gitText[p.Git]; text != "" {
		line("%s", text)
	}
	for _, problem := range p.Problems {
		line("Problem: %s", problem)
	}
	if len(p.TooLarge) > 0 {
		line("Over 100 MB and so left out of git: %s", names(p.TooLarge))
	}
	if len(p.Conflicts) > 0 {
		line("The user has to choose: changed here and in git's online copy: %s", names(paths(p.Conflicts)))
	}
	if len(p.Folders) == 0 {
		line("Everything goes to git.")
		return b.String()
	}
	line("Folders that don't go to git with the rest:")
	for _, f := range p.Folders {
		status := ""
		if f.To == "cloud" {
			status = ": " + statusText[f.Status]
			if f.Status == "syncing" && f.Progress.TotalFiles > 0 {
				status += fmt.Sprintf(", %d of %d files", f.Progress.Files, f.Progress.TotalFiles)
			}
		}
		line("- %s -> %s%s", f.Path, destination(f), status)
		if f.Problem != nil {
			line("  Problem: %s", f.Problem)
		}
		switch f.Emptied {
		case "here":
			line("  The user has to choose: every file is gone from this PC, but not from the account. Nothing was changed.")
		case "there":
			line("  The user has to choose: every file is gone from the account, but not from this PC. Nothing was changed.")
		}
		if len(f.Conflicts) > 0 {
			line("  The user has to choose: changed here and in the account: %s", names(paths(f.Conflicts)))
		}
		if len(f.InUse) > 0 {
			line("  In use, for the next sync: %s", names(f.InUse))
		}
	}
	return b.String()
}

// needsUser reports whether only the user can take this further.
func needsUser(p project) bool {
	if len(p.Conflicts)+len(p.Problems) > 0 {
		return true
	}
	for _, f := range p.Folders {
		if len(f.Conflicts) > 0 || f.Emptied != "" || f.Problem != nil {
			return true
		}
	}
	return false
}

// overview is one line for each project.
func overview(s state) string {
	var b strings.Builder
	if s.Paused {
		b.WriteString("Syncing is paused by the user.\n")
	}
	if len(s.Projects) == 0 {
		b.WriteString("There are no projects yet.\n")
	}
	for _, p := range s.Projects {
		attention := ""
		if needsUser(p) {
			attention = " [needs the user]"
		}
		fmt.Fprintf(&b, "%s: %s%s\n    %s\n", p.Name, statusText[p.Status], attention, p.Root)
	}
	if len(s.Accounts) > 0 {
		var accounts []string
		for _, a := range s.Accounts {
			accounts = append(accounts, a.Name+" ("+a.Service+")")
		}
		fmt.Fprintf(&b, "Accounts: %s\n", strings.Join(accounts, ", "))
	}
	return b.String()
}

func (v changes) String() string {
	switch {
	case v.GitMissing:
		return "Git isn't installed, so nothing is saved in git.\n"
	case !v.Repo:
		return "The project isn't in git, so nothing is saved in git.\n"
	case len(v.Files) == 0:
		return "Nothing has changed since the last sync.\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The next sync saves these in git (%d):\n", len(v.Files))
	for _, f := range v.Files[:min(len(v.Files), listed)] {
		what := ""
		if f.Folder {
			what = " folder"
		}
		fmt.Fprintf(&b, "- %s%s: %s\n", f.Kind, what, f.Path)
	}
	if more := len(v.Files) - listed; more > 0 {
		fmt.Fprintf(&b, "and %d more\n", more)
	}
	return b.String()
}

func paths(conflicts []conflict) []string {
	out := make([]string, len(conflicts))
	for i, c := range conflicts {
		out[i] = c.Path
	}
	return out
}

func names(files []string) string {
	text := strings.Join(files[:min(len(files), listed)], ", ")
	if more := len(files) - listed; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text
}
