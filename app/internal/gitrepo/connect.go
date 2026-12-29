package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	// ErrPartOfBigger means that connecting the project would push files
	// outside it too.
	ErrPartOfBigger = errors.New("the project is inside a bigger git repository; connect that one with git itself")
	// ErrOtherContent means the repository online isn't this project's.
	ErrOtherContent = errors.New("that repository already has files that aren't from this project; use an empty one, without even a README")
)

// Online is the address of the project's online copy, without any login in it,
// or "". It is local if that is a folder on this PC.
func (r *Repo) Online(ctx context.Context) (address string, local bool, err error) {
	name, err := r.remote(ctx)
	if errors.Is(err, ErrNoRemote) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	out, err := r.git(ctx, "remote", "get-url", "--", name)
	if err != nil {
		return "", false, err
	}
	address = strings.TrimSpace(out)
	if u, err := url.Parse(address); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
		u.User = nil
		address = u.String()
	}
	if filepath.VolumeName(address) != "" && !strings.HasPrefix(filepath.FromSlash(address), `\\`) {
		return filepath.FromSlash(address), true, nil
	}
	return address, false, nil
}

// CanConnect reports, as an error, why the project can't get an online copy.
func (r *Repo) CanConnect() error {
	if r.prefix != "" {
		return ErrPartOfBigger
	}
	return nil
}

// Connect makes the repository at address the project's online copy. It must
// be empty, or hold versions of this same project. It takes the place of the
// one there was, which isn't changed itself. Nothing is pushed yet.
func (r *Repo) Connect(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if _, err := CloneName(address); err != nil {
		return err
	}
	if err := r.CanConnect(); err != nil {
		return err
	}
	// After "--", an address can't be taken for an option.
	refs, err := r.git(ctx, "ls-remote", "--", address)
	if err != nil {
		return fmt.Errorf("can't open that repository: %w", err)
	}
	if strings.TrimSpace(refs) != "" {
		if err := r.shares(ctx, address); err != nil {
			return err
		}
	}
	ctx = context.WithoutCancel(ctx) // not without any
	name, err := r.remote(ctx)
	if errors.Is(err, ErrNoRemote) {
		_, err = r.git(ctx, "remote", "add", "--", "origin", address)
		return err
	}
	if err != nil {
		return err
	}
	old, err := r.git(ctx, "remote", "get-url", "--", name)
	if err != nil {
		return err
	}
	// Not "set-url": what git knows of the old one's versions has to go too.
	if _, err := r.git(ctx, "remote", "remove", name); err != nil {
		return err
	}
	if _, err = r.git(ctx, "remote", "add", "--", name, address); err != nil {
		_, undo := r.git(ctx, "remote", "add", "--", name, strings.TrimSpace(old))
		return errors.Join(err, undo)
	}
	return nil
}

// OnlyHolds reports whether no version in the repository has a file other than
// these. The project must be the whole repository, without an online copy.
func (r *Repo) OnlyHolds(ctx context.Context, files ...string) (bool, error) {
	if r.prefix != "" {
		return false, nil
	}
	if remote, err := r.HasRemote(ctx); err != nil || remote {
		return false, err
	}
	out, err := r.git(ctx, "log", "--all", "-m", "--root", "--format=", "--name-only", "-z")
	if err != nil {
		return false, err
	}
	for name := range strings.SplitSeq(out, "\x00") {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(files, name) {
			return false, nil
		}
	}
	return true, nil
}

// TakeOver makes the repository at address the project's online copy, and its
// files the project's. What is here is replaced, so ask OnlyHolds first.
func (r *Repo) TakeOver(ctx context.Context, address string) (err error) {
	if _, err := r.git(ctx, "remote", "add", "--", "origin", strings.TrimSpace(address)); err != nil {
		return err
	}
	last := context.WithoutCancel(ctx) // not halfway
	defer func() {
		if err != nil {
			_, undo := r.git(last, "remote", "remove", "origin")
			err = errors.Join(err, undo)
		}
	}()
	if _, err := r.git(ctx, "fetch", "--quiet", "origin"); err != nil {
		return err
	}
	if _, err := r.git(ctx, "remote", "set-head", "origin", "--auto"); err != nil {
		return err
	}
	head, err := r.git(ctx, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		return err
	}
	branch := strings.TrimPrefix(strings.TrimSpace(head), "origin/")
	_, err = r.git(last, "checkout", "--quiet", "--force", "-B", branch, "--track", "origin/"+branch)
	return err
}

// shares fails unless the repository at address has a version in common with
// this one.
func (r *Repo) shares(ctx context.Context, address string) error {
	if ok, err := r.is(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return err
	} else if !ok {
		return ErrOtherContent
	}
	if _, err := r.git(ctx, "fetch", "--quiet", "--no-tags", "--", address); err != nil {
		return err
	}
	if ok, err := r.is(ctx, "merge-base", "HEAD", "FETCH_HEAD"); err != nil {
		return err
	} else if !ok {
		return ErrOtherContent
	}
	return nil
}

// Login is what Git's credential helper has for a site. The password must not
// be kept, logged or shown.
type Login struct {
	Password string

	r           *Repo
	description string // as the helper wants it back
}

// ErrNoLogin means that Git has no login for a site, and got none by asking.
var ErrNoLogin = errors.New("git has no login for this site")

// GetLogin asks Git for the user's login for host. If there is none yet, Git's
// credential helper opens its own window.
func GetLogin(ctx context.Context, host string) (*Login, error) {
	exe, err := findGit()
	if err != nil {
		return nil, err
	}
	l := &Login{r: &Repo{exe: exe, root: os.TempDir()}}
	l.description, err = l.r.gitInput(ctx, "protocol=https\nhost="+host+"\n\n", "credential", "fill")
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for line := range strings.Lines(l.description) {
		if password, found := strings.CutPrefix(line, "password="); found {
			l.Password = strings.TrimRight(password, "\r\n")
		}
	}
	if err != nil || l.Password == "" {
		return nil, ErrNoLogin // git's own words could hold part of a login
	}
	return l, nil
}

// Keep tells Git that the login works, which is when it stores a new one.
func (l *Login) Keep(ctx context.Context) error { return l.tell(ctx, "approve") }

// Reject makes Git forget a login that no longer works.
func (l *Login) Reject(ctx context.Context) error { return l.tell(ctx, "reject") }

func (l *Login) tell(ctx context.Context, what string) error {
	if _, err := l.r.gitInput(ctx, l.description+"\n", "credential", what); err != nil {
		return errors.New("git's credential helper failed")
	}
	return nil
}
