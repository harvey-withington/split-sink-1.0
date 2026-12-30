package syncer

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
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
	Asking    Status = "asking"    // the user has to choose something
	Failed    Status = "failed"
)

// Code says what kind of problem there is, for the UI to put into words.
type Code string

const (
	ProjectMissing Code = "projectMissing" // the folder is there, and .split-sink isn't
	ProjectGone    Code = "projectGone"    // nor is the folder
	ProjectMoved   Code = "projectMoved"   // Detail is the folder it is in now
	NewerVersion   Code = "newerVersion"
	Copied         Code = "copied" // the folder is a copy of another project
	FolderMissing  Code = "folderMissing"
	SignIn         Code = "signIn"
	NoGoogleClient Code = "noGoogleClient"
	Offline        Code = "offline"
	IgnoreBlock    Code = "ignoreBlock"
	PushBehind     Code = "pushBehind"
	NoIdentity     Code = "noIdentity"    // git doesn't know the user's name
	NotInDrive     Code = "notInDrive"    // Detail is the account
	NoDriveFolder  Code = "noDriveFolder" // the project file doesn't name it yet
	PlaceGone      Code = "placeGone"     // a share or drive isn't connected
	Recipe         Code = "recipe"        // an account's recipe needs the user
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
	// Conflicts are the files that changed here and in Drive.
	Conflicts []conflict.File `json:"conflicts"`
	// Emptied is the side where every file is gone, if the user has to say
	// whether that was meant.
	Emptied cloud.Emptied `json:"emptied"`
	Problem *Problem      `json:"problem"`
	// Tracked is how many of its files are still in git.
	Tracked int `json:"tracked"`
}

// Git is where the files of a project go that have no other destination.
type Git string

const (
	GitUnknown Git = ""        // until the first sync
	GitMissing Git = "missing" // it isn't installed
	GitNone    Git = "none"    // the project isn't a repository
	GitLocal   Git = "local"   // versions on this PC only
	GitOnline  Git = "online"
)

// Project is a project's state.
type Project struct {
	Root   string `json:"root"`
	Name   string `json:"name"`
	Status Status `json:"status"`
	// StartedBy is the program that asked for the last sync, or "" for the user.
	StartedBy string    `json:"startedBy"`
	LastSync  time.Time `json:"lastSync"` // when everything last synced; zero if never
	Folders   []Folder  `json:"folders"`
	Problems  []Problem `json:"problems"` // those of no one folder
	Git       Git       `json:"git"`
	// Conflicts are the files that changed here and in git's online copy.
	Conflicts []conflict.File `json:"conflicts"`
	// TooLarge are the files that were left out of git, as git hosts refuse them.
	TooLarge []string `json:"tooLarge"`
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
	case errors.Is(err, cloud.ErrPlaceGone):
		code = PlaceGone
	case errors.Is(err, cloud.ErrRecipe):
		code = Recipe
	case errors.Is(err, gitrepo.ErrIgnoreBlock):
		code = IgnoreBlock
	case errors.Is(err, gitrepo.ErrBehind):
		code = PushBehind
	case errors.Is(err, gitrepo.ErrNoIdentity):
		code = NoIdentity
	case errors.Is(err, errNoDriveFolder):
		code = NoDriveFolder
	case errors.As(err, &network) && !errors.Is(err, context.Canceled):
		code = Offline
	}
	return &Problem{Code: code, Detail: err.Error()}
}

func noConflicts() []conflict.File { return []conflict.File{} } // not null in JSON
