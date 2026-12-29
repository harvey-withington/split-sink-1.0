package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

var (
	// ErrPartOfBigger means that connecting the project would push files
	// outside it too.
	ErrPartOfBigger = errors.New("the project is inside a bigger git repository; connect that one with git itself")
	// ErrConnected means there already is an online copy.
	ErrConnected = errors.New("this project has an online copy already")
	// ErrOtherContent means the repository online isn't this project's.
	ErrOtherContent = errors.New("that repository already has files that aren't from this project; use an empty one, without even a README")
)

// CanConnect reports, as an error, why the project can't get an online copy.
func (r *Repo) CanConnect(ctx context.Context) error {
	if r.prefix != "" {
		return ErrPartOfBigger
	}
	names, err := r.git(ctx, "remote")
	if err == nil && strings.TrimSpace(names) != "" {
		err = ErrConnected
	}
	return err
}

// Connect makes the repository at address the project's online copy. It must
// be empty, or hold versions of this same project. Nothing is pushed yet.
func (r *Repo) Connect(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if _, err := CloneName(address); err != nil {
		return err
	}
	if err := r.CanConnect(ctx); err != nil {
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
	_, err = r.git(ctx, "remote", "add", "--", "origin", address)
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
