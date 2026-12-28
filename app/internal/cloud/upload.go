package cloud

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	// Only these two backends are built in.
	_ "github.com/rclone/rclone/backend/drive"
	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/accounting"
	"github.com/rclone/rclone/fs/fserrors"
	"github.com/rclone/rclone/fs/sync"
)

// progressEvery is how often an upload reports.
const progressEvery = 250 * time.Millisecond

// partialSuffix ends the name of a file that is still being downloaded. One is
// left behind if the PC loses power, and must not be uploaded.
const partialSuffix = ".ss-partial"

// Progress is how far an upload or download has got. The totals grow while
// rclone is still finding files. Files that are there already aren't counted.
type Progress struct {
	Bytes      int64 `json:"bytes"`
	TotalBytes int64 `json:"totalBytes"`
	Files      int64 `json:"files"`
	TotalFiles int64 `json:"totalFiles"`
}

// Copy is a folder to upload or download.
type Copy struct {
	Account string
	// Folder is on this PC.
	Folder string
	// RemotePath is where it goes in the account's Drive.
	RemotePath string
	// Previous is the Drive folder that receives the old versions of changed
	// files. It should be a new one for each upload.
	Previous string
	// Replace uploads files that are older than the ones in Drive as well.
	Replace bool
}

// Left is the files an upload left alone, by their path in the folder.
type Left struct {
	// InUse are open in another program, and are for next time.
	InUse []string
	// Newer are newer in Drive than here, and differ: most likely another PC
	// uploaded them.
	Newer []string
}

// Upload copies new and changed files to an account's Drive. It never deletes
// anything there: the old version of a changed file moves to Previous. Leaving
// a file alone isn't an error.
func (c *Cloud) Upload(ctx context.Context, job Copy, report func(Progress)) (Left, error) {
	remote, err := c.remote(job.Account)
	if err != nil {
		return Left{}, err
	}
	left, err := copyDir(ctx, job.Folder, remote+":"+job.RemotePath, remote+":"+job.Previous, job.Replace, report)
	return left, signInError(err)
}

// Exists reports whether an account's Drive has something at remotePath that
// Split Sink put there. Drive doesn't show it anything else.
func (c *Cloud) Exists(ctx context.Context, account, remotePath string) (bool, error) {
	remote, err := c.remote(account)
	if err != nil {
		return false, err
	}
	found, err := exists(ctx, remote+":"+remotePath)
	return found, signInError(err)
}

// MakeFolder creates a folder in an account's Drive, if it isn't there yet.
func (c *Cloud) MakeFolder(ctx context.Context, account, remotePath string) error {
	remote, err := c.remote(account)
	if err != nil {
		return err
	}
	f, err := fs.NewFs(ctx, remote+":"+remotePath)
	if err != nil {
		return signInError(err)
	}
	return signInError(f.Mkdir(ctx, ""))
}

// Temporary reports whether an error may go away if the upload is repeated.
func Temporary(err error) bool {
	var network net.Error
	return errors.As(err, &network) || fserrors.IsRetryError(err) || fserrors.ShouldRetry(err)
}

func signInError(err error) error {
	if err != nil && strings.Contains(err.Error(), "invalid_grant") {
		return fmt.Errorf("%w (%v)", ErrSignInAgain, err)
	}
	return err
}

func exists(ctx context.Context, path string) (bool, error) {
	f, err := fs.NewFs(ctx, path)
	if errors.Is(err, fs.ErrorIsFile) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	_, err = f.List(ctx, "")
	if errors.Is(err, fs.ErrorDirNotFound) {
		return false, nil
	}
	return err == nil, err
}

var copies atomic.Int64

// copyDir copies the folder dir to any rclone destination. previous must be on
// the same remote as dst.
func copyDir(ctx context.Context, dir, dst, previous string, replace bool, report func(Progress)) (Left, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return Left{}, err
	}
	if !info.IsDir() {
		return Left{}, errors.New(dir + " isn't a folder")
	}
	// rclone moves the old version away before it opens the new one, so a file
	// it can't open would vanish from its usual place in the cloud.
	inUse, err := findInUse(ctx, dir)
	if err != nil {
		return Left{}, err
	}
	ctx, err = without(ctx, inUse)
	if err != nil {
		return Left{}, err
	}
	left, err := copyFiles(ctx, dir, dst, previous, replace, report)
	left.InUse = append(inUse, left.InUse...)
	return left, err
}

// copyFiles does the copying. Of the files in use, it returns those that came
// into use since the check for that.
func copyFiles(ctx context.Context, dir, dst, previous string, replace bool, report func(Progress)) (left Left, err error) {
	ctx, options := fs.AddConfig(ctx)
	options.BackupDir = previous
	options.UpdateOlder = !replace
	var newer collected
	ctx = onSkipped(ctx, func(ctx context.Context, here, there fs.Object) {
		if there.ModTime(ctx).After(here.ModTime(ctx)) && differ(ctx, here, there) {
			newer.add(here.Remote())
		}
	})
	left.InUse, err = transfer(ctx, dir, dst, report)
	left.Newer = newer.sorted()
	return left, err
}

// transfer runs rclone's copy as ctx has configured it, and returns the files
// that it couldn't read because they are in use.
func transfer(ctx context.Context, src, dst string, report func(Progress)) ([]string, error) {
	// Each copy has its own counters, or they would add up.
	ctx = accounting.WithStatsGroup(ctx, fmt.Sprintf("copy-%d", copies.Add(1)))
	from, err := fs.NewFs(ctx, src)
	if err != nil {
		return nil, err
	}
	to, err := fs.NewFs(ctx, dst)
	if err != nil {
		return nil, err
	}

	stats := accounting.Stats(ctx).SetMaxCompletedTransfers(-1) // keep every failure
	done := make(chan error, 1)
	go func() { done <- sync.CopyDir(ctx, to, from, false) }()
	ticker := time.NewTicker(progressEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			report(progressOf(stats))
		case err := <-done:
			report(progressOf(stats))
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return sortFailures(stats, err)
		}
	}
}

// sortFailures separates files that came into use during the upload from
// errors that matter.
func sortFailures(stats *accounting.StatsInfo, err error) ([]string, error) {
	if err == nil {
		return nil, nil
	}
	var inUse []string
	for _, t := range stats.Transferred() {
		switch {
		case t.Error == nil:
		case isInUse(t.Error):
			inUse = append(inUse, t.Name)
		default:
			return inUse, fmt.Errorf("%s: %w", t.Name, t.Error)
		}
	}
	if isInUse(err) && stats.GetErrors() <= int64(len(inUse)) {
		return inUse, nil
	}
	return inUse, err
}

func progressOf(stats *accounting.StatsInfo) Progress {
	out, err := stats.RemoteStats(true)
	if err != nil {
		return Progress{}
	}
	number := func(key string) int64 {
		n, _ := out.GetInt64(key)
		return n
	}
	return Progress{
		Bytes:      number("bytes"),
		TotalBytes: number("totalBytes"),
		Files:      number("transfers"),
		TotalFiles: number("totalTransfers"),
	}
}
