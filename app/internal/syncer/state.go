package syncer

import (
	"context"
	"errors"
	"net"
	"os"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// Status is where a project or one of its folders stands.
type Status string

const (
	Idle      Status = "idle" // not synced since the app started
	Queued    Status = "queued"
	Syncing   Status = "syncing"
	Synced    Status = "synced"
	WillRetry Status = "willRetry" // some files were in use
	Failed    Status = "failed"

	Downloading Status = "downloading"
	Downloaded  Status = "downloaded"
)

// Code says what kind of problem there is, for the UI to put into words.
type Code string

const (
	ProjectMissing Code = "projectMissing"
	NewerVersion   Code = "newerVersion"
	Copied         Code = "copied" // the folder is a copy of another project
	FolderMissing  Code = "folderMissing"
	SignIn         Code = "signIn"
	NoGoogleClient Code = "noGoogleClient"
	Offline        Code = "offline"
	IgnoreBlock    Code = "ignoreBlock"
	PushBehind     Code = "pushBehind"
	NewerInDrive   Code = "newerInDrive"  // Folder.Newer says which files
	NotInDrive     Code = "notInDrive"    // Detail is the account
	NoDriveFolder  Code = "noDriveFolder" // the project file doesn't name it yet
	Other          Code = "other"
)

// Problem is something the user should know about.
type Problem struct {
	Code   Code   `json:"code"`
	Detail string `json:"detail"`
}

// Folder is a routed folder's state.
type Folder struct {
	Path     string              `json:"path"`
	To       project.Destination `json:"to"`
	Account  string              `json:"account"`
	Status   Status              `json:"status"`
	Progress cloud.Progress      `json:"progress"`
	InUse    []string            `json:"inUse"`
	// Newer are the files that weren't uploaded, as Drive has newer ones.
	Newer []string `json:"newer"`
	// Differs are the files that a download left alone, as they aren't the
	// same as the ones in Drive.
	Differs []string `json:"differs"`
	// InDrive is whether the project file says where it is in Drive.
	InDrive bool     `json:"inDrive"`
	Problem *Problem `json:"problem"`
	// Tracked is how many of its files are still in git.
	Tracked int `json:"tracked"`
}

// Project is a project's state.
type Project struct {
	Root     string    `json:"root"`
	Name     string    `json:"name"`
	Status   Status    `json:"status"`
	LastSync time.Time `json:"lastSync"` // when everything last synced; zero if never
	Folders  []Folder  `json:"folders"`
	Problems []Problem `json:"problems"` // those of no one folder
}

// errNoDriveFolder means the project file doesn't name a folder's Drive folder.
var errNoDriveFolder = errors.New("the project doesn't say where this folder is in Drive")

// errCopied means two folders on this PC hold the same project.
type errCopied struct{ other string }

func (e errCopied) Error() string { return "this is a copy of the project in " + e.other }

func problemOf(err error) *Problem {
	code := Other
	var network net.Error
	var copied errCopied
	switch {
	case errors.Is(err, project.ErrNotProject):
		code = ProjectMissing
	case errors.Is(err, project.ErrReadOnly):
		code = NewerVersion
	case errors.As(err, &copied):
		code = Copied
	case errors.Is(err, cloud.ErrSignInAgain):
		code = SignIn
	case errors.Is(err, cloud.ErrNoGoogleClient):
		code = NoGoogleClient
	case errors.Is(err, gitrepo.ErrIgnoreBlock):
		code = IgnoreBlock
	case errors.Is(err, gitrepo.ErrBehind):
		code = PushBehind
	case errors.Is(err, errNoDriveFolder):
		code = NoDriveFolder
	case errors.As(err, &network) && !errors.Is(err, context.Canceled):
		code = Offline
	}
	return &Problem{Code: code, Detail: err.Error()}
}

// missing reports whether a routed folder is gone from this PC.
func missing(path string) bool {
	info, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir()
}
