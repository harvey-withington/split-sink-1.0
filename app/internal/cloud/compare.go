package cloud

import (
	"cmp"
	"context"
	"errors"
	"io"
	"time"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/hash"
	"github.com/rclone/rclone/fs/operations"
)

// comparer knows what a service can tell about its files. Drive and S3 have an
// MD5 ready, Dropbox has a checksum of its own, a share has to read the whole
// file for one, and FTP has none. All that is needed of a service is that a
// file's size or time changes when the file does.
type comparer struct {
	// sum is the checksum to compare by, which is only ever worked out here if the
	// service has none.
	sum hash.Type
	// ready means that the service has that at hand, and slow that it would have to
	// read the file for it.
	ready, slow bool
	// keepsTime means that a file there has the time it had here.
	keepsTime bool
	// inPieces means that an upload that is cut off can leave a piece of the file under
	// its own name, and rclone does nothing about it.
	inPieces bool
	// window is by how much the same time can differ.
	window time.Duration
}

// serverTime is how exact the time is of a service that sets it by itself.
const serverTime = time.Second

// lessThan is for a time in whole steps, such as seconds: what is remembered is
// the server's own time, so one whole step further is a change.
func lessThan(step time.Duration) time.Duration { return step - time.Millisecond }

func newComparer(ctx context.Context, here, there fs.Fs) comparer {
	c := comparer{sum: hash.MD5, window: time.Millisecond}
	if backend := fs.FindFromFs(there); backend != nil {
		c.inPieces = backend.Name == "webdav"
	}
	if common := there.Hashes().Overlap(here.Hashes()); common.Count() > 0 {
		c.ready = true
		if !common.Contains(hash.MD5) {
			c.sum = common.GetOne()
		}
	}
	if c.ready && there.Features().SlowHash {
		c.ready, c.slow = false, true
	}
	if precision := there.Precision(); precision == fs.ModTimeNotSupported {
		c.window = lessThan(serverTime)
	} else {
		c.keepsTime = true
		c.window = max(c.window, lessThan(precision), time.Duration(fs.GetConfig(ctx).ModifyWindow))
	}
	return c
}

// recall is the remembered checksum, or "" if it is of another kind.
func (c comparer) recall(known *remembered) string {
	if cmp.Or(known.Hash, hash.MD5.String()) != c.sum.String() {
		return ""
	}
	return known.Sum
}

func within(a, b time.Time, window time.Duration) bool { return a.Sub(b).Abs() <= window }

// sameTimeHere is for two times of the file on this PC.
func sameTimeHere(a, b time.Time) bool { return within(a, b, time.Millisecond) }

func (c comparer) changedHere(ctx context.Context, here fs.Object, known *remembered) (bool, error) {
	if here.Size() != known.Size {
		return true, nil
	}
	if sameTimeHere(here.ModTime(ctx), known.Here) {
		return false, nil
	}
	sum, err := here.Hash(ctx, c.sum)
	return c.recall(known) == "" || sum != c.recall(known), err
}

func (c comparer) changedThere(ctx context.Context, there fs.Object, known *remembered) (bool, error) {
	if there.Size() != known.Size {
		return true, nil
	}
	sameTime := func() bool { return within(there.ModTime(ctx), known.There, c.window) }
	if c.slow && sameTime() {
		return false, nil
	}
	if c.ready || c.slow {
		sum, err := there.Hash(ctx, c.sum)
		if err != nil || sum != "" && c.recall(known) != "" {
			return sum != c.recall(known), err
		}
	}
	return !sameTime(), nil
}

// unchangedThere checks that a file there is as it was when it was compared. Some
// servers give its time in seconds at one moment and more exactly at another, so
// a checksum counts for more.
func (c comparer) unchangedThere(ctx context.Context, there fs.Fs, before fs.Object) error {
	err := unchanged(ctx, there, before, c.window)
	if !c.ready || !errors.Is(err, errMeanwhile) {
		return err
	}
	now, lost := there.NewObject(ctx, before.Remote())
	if lost != nil || now.Size() != before.Size() {
		return err
	}
	a, errA := now.Hash(ctx, c.sum)
	b, errB := before.Hash(ctx, c.sum)
	if errA != nil || errB != nil || a == "" || a != b {
		return err
	}
	return nil
}

// same reports whether the two sides have the same content. Without a checksum
// that means reading the file there, which is only needed when nothing is
// remembered of it, or it changed on both sides.
func (c comparer) same(ctx context.Context, here, there fs.Object) (bool, error) {
	if here.Size() != there.Size() {
		return false, nil
	}
	if c.keepsTime && sameTimeHere(here.ModTime(ctx), there.ModTime(ctx)) {
		return true, nil
	}
	if c.ready || c.slow {
		a, err := there.Hash(ctx, c.sum)
		if err != nil {
			return false, err
		}
		if a != "" {
			b, err := here.Hash(ctx, c.sum)
			return a == b, err
		}
	}
	return sameContent(ctx, here, there)
}

// sameContent reads both files. It isn't counted as a transfer.
func sameContent(ctx context.Context, a, b fs.Object) (same bool, err error) {
	var in [2]io.ReadCloser
	for i, o := range []fs.Object{a, b} {
		if in[i], err = operations.Open(ctx, o); err != nil {
			return false, err
		}
		defer in[i].Close()
	}
	return operations.CheckEqualReaders(in[0], in[1])
}

// sumOf is the checksum to remember of a file that is the same on both sides. It
// is "" if the file here has changed since: the next sync sees that.
func (c comparer) sumOf(ctx context.Context, here, there fs.Object) (string, error) {
	if c.ready {
		if sum, err := there.Hash(ctx, c.sum); err != nil || sum != "" {
			return sum, err
		}
	}
	size, changed := here.Size(), here.ModTime(ctx)
	sum, err := here.Hash(ctx, c.sum)
	if here.Size() != size || !here.ModTime(ctx).Equal(changed) {
		sum = ""
	}
	return sum, err
}
