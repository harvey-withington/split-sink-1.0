package cloud

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	// Only these backends are built in: Drive and those in backends.
	_ "github.com/rclone/rclone/backend/drive"
	_ "github.com/rclone/rclone/backend/ftp"
	_ "github.com/rclone/rclone/backend/local"
	_ "github.com/rclone/rclone/backend/s3"
	_ "github.com/rclone/rclone/backend/sftp"
	_ "github.com/rclone/rclone/backend/webdav"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/fserrors"
	"golang.org/x/sys/windows"
)

// Exists reports whether an account has something at remotePath. Drive only shows
// what Split Sink put there.
func (c *Cloud) Exists(ctx context.Context, account, remotePath string) (bool, error) {
	ctx = c.withPatience(ctx, account)
	_, base, err := c.remote(ctx, account)
	if err != nil {
		return false, signInError(err)
	}
	found, err := exists(ctx, base+remotePath)
	return found, signInError(err)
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

// MakeFolder creates a folder in an account, if it isn't there yet.
func (c *Cloud) MakeFolder(ctx context.Context, account, remotePath string) error {
	ctx = c.withPatience(ctx, account)
	_, base, err := c.remote(ctx, account)
	if err != nil {
		return signInError(err)
	}
	f, err := fs.NewFs(ctx, base+remotePath)
	if err != nil {
		return signInError(err)
	}
	return signInError(f.Mkdir(ctx, ""))
}

// Temporary reports whether an error may go away if the sync is repeated.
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

// isInUse reports whether a file couldn't be read or moved because another
// program has it open or is still writing it.
func isInUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		err != nil && strings.Contains(err.Error(), "source file is being updated")
}
