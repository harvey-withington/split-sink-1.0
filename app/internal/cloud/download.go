package cloud

import (
	"context"
	"errors"
	"os"
	"slices"
	gosync "sync"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/operations"
)

// ErrNotInDrive means an account's Drive has no such folder that Split Sink
// can see. It only sees what was uploaded with the same Google account.
var ErrNotInDrive = errors.New("Google Drive has no such folder for this account")

// Download copies the files that this PC doesn't have from an account's Drive.
// It never changes or deletes a local file: those that differ from the ones in
// Drive are left alone and returned.
func (c *Cloud) Download(ctx context.Context, job Copy, report func(Progress)) (differs []string, err error) {
	remote, err := c.remote(job.Account)
	if err != nil {
		return nil, err
	}
	differs, err = fetchDir(ctx, remote+":"+job.RemotePath, job.Folder, report)
	return differs, signInError(err)
}

// fetchDir copies what dir lacks from any rclone source.
func fetchDir(ctx context.Context, src, dir string, report func(Progress)) ([]string, error) {
	ctx, options := fs.AddConfig(ctx)
	options.IgnoreExisting = true
	options.PartialSuffix = partialSuffix
	var differs collected
	ctx = onSkipped(ctx, func(ctx context.Context, there, here fs.Object) {
		if differ(ctx, there, here) {
			differs.add(here.Remote())
		}
	})
	_, err := transfer(ctx, src, dir, report)
	if errors.Is(err, fs.ErrorDirNotFound) {
		return nil, ErrNotInDrive
	}
	if err != nil {
		return differs.sorted(), err
	}
	return differs.sorted(), os.MkdirAll(dir, 0o755) // it may be empty in Drive
}

// onSkipped calls back, from several goroutines, for each file rclone finds on
// both sides and doesn't copy.
func onSkipped(ctx context.Context, skipped func(ctx context.Context, src, dst fs.Object)) context.Context {
	return operations.WithLogger(ctx, func(ctx context.Context, sigil operations.Sigil, src, dst fs.DirEntry, _ error) {
		from, isFile := src.(fs.Object)
		to, isFileToo := dst.(fs.Object)
		if sigil == operations.Match && isFile && isFileToo {
			skipped(ctx, from, to)
		}
	})
}

// differ compares two files. It only reads them when their size is the same
// and their time isn't.
func differ(ctx context.Context, a, b fs.Object) bool {
	if a.Size() != b.Size() {
		return true
	}
	apart := a.ModTime(ctx).Sub(b.ModTime(ctx)).Abs()
	if apart < fs.GetModifyWindow(ctx, a.Fs(), b.Fs()) {
		return false
	}
	same, _, err := operations.CheckHashes(ctx, a, b)
	return err != nil || !same
}

// collected is a list that several goroutines add to.
type collected struct {
	mu    gosync.Mutex
	files []string
}

func (c *collected) add(file string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files = append(c.files, file)
}

func (c *collected) sorted() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Sorted(slices.Values(c.files))
}
