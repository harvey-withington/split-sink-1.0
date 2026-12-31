package cloud

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/accounting"
	"github.com/rclone/rclone/fs/filter"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
)

const (
	// progressEvery is how often a sync reports.
	progressEvery = 250 * time.Millisecond
	// transfers is how many files are copied at once.
	transfers = 4
)

// ignored are files that belong to one PC, and halves of downloads.
var ignored = []string{"Thumbs.db", "desktop.ini", ".DS_Store", "*" + partialSuffix}

// partialSuffix ends the name of an upload that isn't complete yet. One that was
// cut off can stay behind.
const partialSuffix = ".ss-partial"

// IsJunk reports whether files of this name aren't synced.
func IsJunk(name string) bool {
	return slices.ContainsFunc(ignored, func(pattern string) bool {
		match, _ := path.Match(strings.ToLower(pattern), strings.ToLower(name))
		return match
	})
}

// ErrNotInDrive means an account has no such folder that Split Sink can see. In
// Google Drive it only sees what was uploaded with the same account.
var ErrNotInDrive = errors.New("there is no such folder in this account")

// Progress is how far a sync has got, in both directions together.
type Progress struct {
	Bytes      int64 `json:"bytes"`
	TotalBytes int64 `json:"totalBytes"`
	Files      int64 `json:"files"`
	TotalFiles int64 `json:"totalFiles"`
}

// Emptied is the side on which every file of a folder is gone.
type Emptied string

const (
	EmptiedHere  Emptied = "here"
	EmptiedThere Emptied = "there"
)

// Job is a folder to sync.
type Job struct {
	Account string
	// Folder is on this PC, and RemotePath is its folder in the account's Drive.
	Folder     string
	RemotePath string
	// Private is a folder on the same drive as Folder, for what the app keeps
	// about these files. Git ignores it.
	Private string
	// Previous is the Drive folder, and PreviousHere the one on this PC, for
	// files that are replaced or deleted. They should be new for each sync.
	Previous     string
	PreviousHere string
	// Choices are the user's answers to conflicts, by path.
	Choices map[string]conflict.Choice
	// Delete says to go on where a whole folder was emptied, and Restore to
	// bring its files back. With neither, the sync stops and asks.
	Delete, Restore bool

	// place is the ID of the place that the account is now, and source what to call
	// that in the name of a copy. Sync fills them in.
	place, source string
}

func (j Job) label() string { return cmp.Or(j.source, "Drive") }

// Result is what a sync left for later or for the user.
type Result struct {
	// InUse are open in another program or were still changing, and are for
	// next time.
	InUse []string
	// Conflicts changed on both sides. Neither side was touched.
	Conflicts []conflict.File
	// Emptied is set if nothing was done because of that.
	Emptied Emptied
}

// Sync brings a folder and its folder in Drive in line. What changed on one
// side is copied to the other, and what was deleted on one is deleted on the
// other. Nothing is lost: a file that is replaced or deleted is kept in
// Previous or PreviousHere, and one that changed on both sides is left alone.
func (c *Cloud) Sync(ctx context.Context, job Job, report func(Progress)) (Result, error) {
	ctx = c.withPatience(ctx, job.Account)
	a, base, err := c.remote(ctx, job.Account)
	if err != nil {
		return Result{}, signInError(err)
	}
	job.place = a.Place
	if !a.IsGoogle() {
		job.source = a.Name
	}
	if a.Recipe == "folder" && overlap(job.Folder, strings.TrimPrefix(base, sectionFor(a.Name)+":")+ownFolder) {
		return Result{}, fmt.Errorf("%s is in the folder that %s syncs to, or the other way round", job.Folder, a.Name)
	}
	stillThere := func() error { return c.check(ctx, a, base) }
	result, err := syncDir(ctx, job, base+job.RemotePath, base+job.Previous, stillThere, report)
	return result, signInError(err)
}

// tries is how often something is tried on a service before its sync stops. With
// rclone's ten, it would take many minutes to say that there is no network.
const tries = 3

// withPatience sets that. Google keeps the ten: it limits how much can be asked
// at once, and expects to be asked again.
func (c *Cloud) withPatience(ctx context.Context, nickname string) context.Context {
	if a, found := c.account(nickname); !found || a.IsGoogle() {
		return ctx
	}
	ctx, config := fs.AddConfig(ctx)
	config.LowLevelRetries = tries
	return ctx
}

// overlap reports whether one of two folders on this PC is in the other.
func overlap(a, b string) bool {
	inside := func(p, q string) bool {
		rel, err := filepath.Rel(filepath.Clean(p), filepath.Clean(q))
		return err == nil && filepath.IsLocal(rel)
	}
	return inside(a, b) || inside(b, a)
}

// ownFolder is the folder in every place that holds the projects.
const ownFolder = "Split Sink"

var groups atomic.Int64

// withCounters gives ctx its own transfer counters, or they would add up.
func withCounters(ctx context.Context) context.Context {
	return accounting.WithStatsGroup(ctx, fmt.Sprintf("sync-%d", groups.Add(1)))
}

// syncDir syncs with any rclone remote.
func syncDir(ctx context.Context, job Job, there, previous string, stillThere func() error, report func(Progress)) (Result, error) {
	ctx, rules := filter.AddConfig(ctx)
	for _, name := range ignored {
		if err := rules.Add(false, name); err != nil {
			return Result{}, err
		}
	}
	ctx, config := fs.AddConfig(ctx)
	config.PartialSuffix = partialSuffix
	s, err := open(withCounters(ctx), job, there, previous, stillThere)
	if err != nil {
		return Result{}, err
	}
	steps, err := s.plan()
	if err != nil || s.result.Emptied != "" {
		return s.result, err
	}
	err = s.run(steps, report)
	// Also after a sync that was cut short: what it did is done.
	return s.result, errors.Join(err, s.known.save(s.file, job.place), s.close())
}
