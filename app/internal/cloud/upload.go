package cloud

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	// Only these two backends are built in.
	_ "github.com/rclone/rclone/backend/drive"
	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/accounting"
	"github.com/rclone/rclone/fs/sync"
)

// progressEvery is how often an upload reports.
const progressEvery = 250 * time.Millisecond

// Progress is how far an upload has got. The totals grow while rclone is
// still finding files. Files already in the cloud aren't counted.
type Progress struct {
	Bytes      int64 `json:"bytes"`
	TotalBytes int64 `json:"totalBytes"`
	Files      int64 `json:"files"`
	TotalFiles int64 `json:"totalFiles"`
}

// Upload copies new and changed files from the folder dir to remotePath in an
// account's Drive. It never deletes anything there.
func (c *Cloud) Upload(ctx context.Context, nickname, dir, remotePath string, report func(Progress)) error {
	remote, err := c.remote(nickname)
	if err != nil {
		return err
	}
	err = copyDir(ctx, dir, remote+":"+remotePath, report)
	if err != nil && strings.Contains(err.Error(), "invalid_grant") {
		return fmt.Errorf("%w (%v)", ErrSignInAgain, err)
	}
	return err
}

var uploads atomic.Int64

// copyDir copies the folder dir to any rclone destination.
func copyDir(ctx context.Context, dir, dst string, report func(Progress)) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New(dir + " isn't a folder")
	}
	// Each upload has its own counters, or they would add up across uploads.
	ctx = accounting.WithStatsGroup(ctx, fmt.Sprintf("upload-%d", uploads.Add(1)))
	from, err := fs.NewFs(ctx, dir)
	if err != nil {
		return err
	}
	to, err := fs.NewFs(ctx, dst)
	if err != nil {
		return err
	}

	stats := accounting.Stats(ctx)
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
				return ctx.Err()
			}
			return err
		}
	}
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
