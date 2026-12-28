package cloud

import (
	"context"
	"errors"
	iofs "io/fs"
	"path/filepath"
	"strings"

	"github.com/rclone/rclone/fs/filter"
	"github.com/rclone/rclone/lib/file"
	"golang.org/x/sys/windows"
)

// isInUse reports whether a file couldn't be read because another program has
// it open or is still writing it.
func isInUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		err != nil && strings.Contains(err.Error(), "source file is being updated")
}

// findInUse lists the files in dir that another program has locked. Any other
// trouble is left for the upload to report.
func findInUse(ctx context.Context, dir string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(dir, func(path string, d iofs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		f, err := file.Open(path)
		if err == nil {
			return f.Close()
		}
		if !isInUse(err) {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		found = append(found, filepath.ToSlash(rel))
		return err
	})
	return found, err
}

var escapeGlob = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`)

// without makes rclone leave out files, and what an interrupted download left.
func without(ctx context.Context, files []string) (context.Context, error) {
	ctx, rules := filter.AddConfig(ctx)
	if err := rules.Add(false, "*"+partialSuffix); err != nil {
		return nil, err
	}
	for _, name := range files {
		if err := rules.Add(false, "/"+escapeGlob.Replace(name)); err != nil {
			return nil, err
		}
	}
	return ctx, nil
}
