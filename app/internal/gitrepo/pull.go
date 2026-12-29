package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
)

// Fetch gets what the remote has, without changing any file. It is separate
// from Merge because it can take long.
func (r *Repo) Fetch(ctx context.Context) error {
	remote, err := r.remote(ctx)
	if errors.Is(err, ErrNoRemote) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = r.git(ctx, "fetch", "--quiet", remote)
	return err
}

// Merge brings in the versions that Fetch got. Changes here must have been
// saved first. Files that were changed on both sides are settled by choices;
// if any is left, nothing is merged and they are returned.
func (r *Repo) Merge(ctx context.Context, choices map[string]conflict.Choice) (conflicts []conflict.File, err error) {
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	theirs, err := r.incoming(ctx)
	if err != nil || theirs == "" {
		return nil, err
	}
	if _, err := r.git(ctx, "var", "GIT_COMMITTER_IDENT"); err != nil {
		return nil, ErrNoIdentity
	}
	ctx = context.WithoutCancel(ctx) // no half a merge
	_, failure := r.git(ctx, "merge", "--ff", "--no-edit", "--quiet", theirs)
	if failure == nil {
		return nil, nil
	}
	if !errors.Is(r.ready(ctx), ErrBusy) {
		return nil, failure // it didn't start
	}
	paths, err := r.unmerged(ctx)
	if err != nil {
		return nil, r.abort(ctx, err)
	}
	for path, sides := range paths {
		if choices[path] == "" {
			conflicts = append(conflicts, r.describe(ctx, path, sides, theirs))
		}
	}
	if len(conflicts) > 0 {
		return conflicts, r.abort(ctx, nil)
	}
	for path, sides := range paths {
		if err := r.resolve(ctx, path, sides, choices[path]); err != nil {
			return nil, r.abort(ctx, err)
		}
	}
	// This fails if there are conflicts in a bigger repository, outside the
	// project.
	if _, err := r.git(ctx, "commit", "--no-edit", "--quiet"); err != nil {
		return nil, r.abort(ctx, errors.Join(failure, err))
	}
	return nil, nil
}

// incoming is the remote branch to merge, or "" if there is nothing new in it.
func (r *Repo) incoming(ctx context.Context) (string, error) {
	if ok, err := r.is(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil || !ok {
		return "", err // no versions yet
	}
	theirs := "@{upstream}"
	if ok, err := r.is(ctx, "rev-parse", "--verify", "--quiet", theirs); err != nil {
		return "", err
	} else if !ok {
		remote, err := r.remote(ctx)
		if errors.Is(err, ErrNoRemote) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		branch, err := r.branch(ctx)
		if err != nil {
			return "", err
		}
		theirs = "refs/remotes/" + remote + "/" + branch
		if ok, err := r.is(ctx, "rev-parse", "--verify", "--quiet", theirs); err != nil || !ok {
			return "", err
		}
	}
	have, err := r.is(ctx, "merge-base", "--is-ancestor", theirs, "HEAD")
	if err != nil || have {
		return "", err
	}
	return theirs, nil
}

// is runs a git command that answers a question with its exit code.
func (r *Repo) is(ctx context.Context, args ...string) (bool, error) {
	_, err := r.git(ctx, args...)
	var failed *Error
	if errors.As(err, &failed) && (failed.Code == 1 || failed.Code == 128 && strings.Contains(failed.Output, "upstream")) {
		return false, nil
	}
	return err == nil, err
}

// sides says which versions of an unmerged file there are: 2 is ours and 3
// theirs. One that is missing was deleted.
type sides struct{ ours, theirs bool }

func (r *Repo) unmerged(ctx context.Context) (map[string]sides, error) {
	out, err := r.git(ctx, "ls-files", "--unmerged", "-z")
	if err != nil {
		return nil, err
	}
	paths := map[string]sides{}
	for entry := range strings.SplitSeq(out, "\x00") {
		// "<mode> <object> <stage>\t<path>"
		info, path, found := strings.Cut(entry, "\t")
		if !found {
			continue
		}
		s := paths[path]
		s.ours = s.ours || strings.HasSuffix(info, " 2")
		s.theirs = s.theirs || strings.HasSuffix(info, " 3")
		paths[path] = s
	}
	return paths, nil
}

func (r *Repo) describe(ctx context.Context, path string, s sides, theirs string) conflict.File {
	file := conflict.File{Path: path}
	side := func(there bool, stage, commit string) (v conflict.Version) {
		if !there {
			return v
		}
		if out, err := r.git(ctx, "cat-file", "-s", ":"+stage+":./"+path); err == nil {
			_, _ = fmt.Sscan(out, &v.Size)
		}
		if out, err := r.git(ctx, "--literal-pathspecs", "log", "-1", "--format=%cI", commit, "--", path); err == nil {
			_ = v.Time.UnmarshalText([]byte(strings.TrimSpace(out)))
		}
		return v
	}
	file.Here, file.There = side(s.ours, "2", "HEAD"), side(s.theirs, "3", theirs)
	return file
}

func (r *Repo) resolve(ctx context.Context, path string, s sides, choice conflict.Choice) error {
	take := func(there bool, flag string) error {
		if !there {
			_, err := r.git(ctx, "--literal-pathspecs", "rm", "--force", "--quiet", "--", path)
			return err
		}
		if _, err := r.git(ctx, "--literal-pathspecs", "checkout", flag, "--", path); err != nil {
			return err
		}
		_, err := r.git(ctx, "--literal-pathspecs", "add", "--", path)
		return err
	}
	switch {
	case choice == conflict.Here, choice == conflict.Both && !s.theirs:
		return take(s.ours, "--ours")
	case choice == conflict.There, choice == conflict.Both && !s.ours:
		return take(s.theirs, "--theirs")
	}
	if err := take(true, "--theirs"); err != nil {
		return err
	}
	full := func(path string) string { return filepath.Join(r.root, filepath.FromSlash(path)) }
	name := conflict.CopyName(path, "Git", func(name string) bool {
		_, err := os.Lstat(full(name))
		return err == nil
	})
	if err := copyFile(full(path), full(name)); err != nil {
		return err
	}
	if _, err := r.git(ctx, "--literal-pathspecs", "add", "--", name); err != nil {
		return err
	}
	// Adding theirs settled the file, so ours comes from the last version.
	_, err := r.git(ctx, "--literal-pathspecs", "checkout", "HEAD", "--", path)
	return err
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func (r *Repo) abort(ctx context.Context, because error) error {
	_, err := r.git(ctx, "merge", "--abort")
	return errors.Join(because, err)
}
