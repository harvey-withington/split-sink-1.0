package cloud

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	// Only these two backends are built in.
	_ "github.com/rclone/rclone/backend/drive"
	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/fserrors"
	"golang.org/x/sys/windows"
)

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
