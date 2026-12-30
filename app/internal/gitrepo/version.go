package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// GitHubLimit is the largest file GitHub accepts. Bitbucket, GitLab and others
// have about the same.
const GitHubLimit = 100 << 20

var (
	// ErrNothingToSave means there are no changes since the last version.
	ErrNothingToSave = errors.New("nothing has changed since the last version")
	// ErrBusy means a merge or similar was left half done.
	ErrBusy = errors.New("git is in the middle of a merge or rebase; finish that first")
	// ErrNoBranch means a commit would belong to no branch and could be lost.
	ErrNoBranch = errors.New("git isn't on a branch; switch to one first")
	// ErrNoIdentity means git doesn't know whose name to put on a version.
	ErrNoIdentity = errors.New("git doesn't know your name and email address yet")
	// ErrBehind means the remote has versions this PC doesn't.
	ErrBehind = errors.New("the online copy has versions this PC doesn't have; sync again")
	// ErrNoRemote means there is nowhere to push to.
	ErrNoRemote = errors.New("this project has no online copy to push to")
)

// ChangeKind is what happened to a file.
type ChangeKind string

const (
	Added    ChangeKind = "added"
	Modified ChangeKind = "modified"
	Deleted  ChangeKind = "deleted"
)

// Change is a file that differs from the last version.
type Change struct {
	Path string     `json:"path"` // from the project root, with forward slashes
	Kind ChangeKind `json:"kind"`
	Size int64      `json:"size"` // 0 when deleted
}

// Changes lists what Save would put in a version.
func (r *Repo) Changes(ctx context.Context) ([]Change, error) {
	out, err := r.git(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--", ".")
	if err != nil {
		return nil, err
	}
	changes := []Change{}
	for entry := range strings.SplitSeq(out, "\x00") {
		if len(entry) < 4 {
			continue
		}
		// Two status letters, for the index and the files, a space, and the
		// path from the top of the repository.
		index, files, path := entry[0], entry[1], strings.TrimPrefix(entry[3:], r.prefix)
		if index == 'U' || files == 'U' || index == files && (index == 'A' || index == 'D') {
			return nil, ErrBusy
		}
		change := Change{Path: path, Kind: Modified}
		info, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(path)))
		switch {
		case errors.Is(err, os.ErrNotExist):
			if index == 'A' {
				continue // added, then deleted, and never in a version
			}
			change.Kind = Deleted
		case err != nil:
			return nil, err
		case index == 'D' && files == ' ':
			change.Kind = Deleted // untracked: gone from git, still on this PC
		default:
			change.Size = info.Size()
			if index == 'A' || index == '?' {
				change.Kind = Added
			}
		}
		// An untracked file git doesn't ignore is listed twice, D then ??.
		if i := slices.IndexFunc(changes, func(c Change) bool { return c.Path == path }); i >= 0 {
			change.Kind = Modified
			changes[i] = change
			continue
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// Save commits everything in the project that isn't ignored, except files that
// GitHub would refuse: with one of those in it, no version could be pushed any
// more. Those are returned. Without a note, it says which files changed.
func (r *Repo) Save(ctx context.Context, note string) (tooLarge []string, err error) {
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	changes, err := r.Changes(ctx)
	if err != nil {
		return nil, err
	}
	changes = slices.DeleteFunc(changes, func(c Change) bool {
		if c.Size > GitHubLimit {
			tooLarge = append(tooLarge, c.Path)
		}
		return c.Size > GitHubLimit
	})
	if len(changes) == 0 {
		return tooLarge, ErrNothingToSave
	}
	if strings.TrimSpace(note) == "" {
		note = summary(changes)
	}
	if _, err := r.git(ctx, "var", "GIT_COMMITTER_IDENT"); err != nil {
		return tooLarge, ErrNoIdentity
	}
	ctx = context.WithoutCancel(ctx) // stopping git here could leave its index locked
	paths := []string{"."}
	for _, path := range tooLarge {
		paths = append(paths, ":(exclude,literal)"+path)
	}
	if _, err := r.git(ctx, append([]string{"add", "--all", "--"}, paths...)...); err != nil {
		return tooLarge, err
	}
	return tooLarge, r.commit(ctx, note)
}

// commit makes a version of what is staged in the project.
func (r *Repo) commit(ctx context.Context, note string) error {
	args := []string{"commit", "--quiet", "--file=-"}
	if r.prefix == "" {
		_, err := r.gitInput(ctx, note, args...)
		return err
	}
	// The repository is bigger than the project: leave out anything staged
	// elsewhere in it. "commit --only" would do that, but also put back the
	// folders that were taken out of git.
	dir, err := os.MkdirTemp("", "split-sink-index")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	own := *r
	own.index = filepath.Join(dir, "index")
	start := []string{"read-tree", "HEAD"}
	if ok, err := r.is(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return err
	} else if !ok {
		start = []string{"read-tree", "--empty"}
	}
	if _, err := own.git(ctx, start...); err != nil {
		return err
	}
	if _, err := own.git(ctx, "rm", "-r", "--cached", "--force", "--quiet", "--ignore-unmatch", "--", "."); err != nil {
		return err
	}
	if n, err := r.Tracked(ctx, "."); err != nil {
		return err
	} else if n > 0 {
		staged, err := r.git(ctx, "write-tree")
		if err != nil {
			return err
		}
		tree := strings.TrimSpace(staged) + ":" + strings.TrimSuffix(r.prefix, "/")
		if _, err := own.git(ctx, "read-tree", "--prefix="+r.prefix, tree); err != nil {
			return err
		}
	}
	_, err = own.gitInput(ctx, note, args...)
	return err
}

func summary(changes []Change) string {
	if len(changes) == 1 {
		return "Sync " + changes[0].Path
	}
	return fmt.Sprintf("Sync %d files", len(changes))
}

// Identity is the name and email address git puts on versions; "" if unset.
func Identity(ctx context.Context) (name, email string, err error) {
	exe, err := findGit()
	if err != nil {
		return "", "", err
	}
	r := &Repo{exe: exe, root: os.TempDir()}
	for key, value := range map[string]*string{"user.name": &name, "user.email": &email} {
		out, err := r.git(ctx, "config", "--global", "--get", key)
		var failed *Error
		if errors.As(err, &failed) && failed.Code == 1 {
			continue // not set
		}
		if err != nil {
			return "", "", err
		}
		*value = strings.TrimSpace(out)
	}
	return name, email, nil
}

// SetIdentity tells git whose name to put on versions, in every repository of
// this Windows user.
func SetIdentity(ctx context.Context, name, email string) error {
	name, email = strings.TrimSpace(name), strings.TrimSpace(email)
	if name == "" || email == "" {
		return errors.New("git needs both a name and an email address")
	}
	exe, err := findGit()
	if err != nil {
		return err
	}
	r := &Repo{exe: exe, root: os.TempDir()}
	for _, setting := range [][2]string{{"user.name", name}, {"user.email", email}} {
		if _, err := r.git(ctx, "config", "--global", setting[0], setting[1]); err != nil {
			return err
		}
	}
	return nil
}

// ready refuses states where a new commit would do harm.
func (r *Repo) ready(ctx context.Context) error {
	out, err := r.git(ctx, "rev-parse", "--git-path", "MERGE_HEAD", "--git-path", "CHERRY_PICK_HEAD",
		"--git-path", "REVERT_HEAD", "--git-path", "rebase-merge", "--git-path", "rebase-apply")
	if err != nil {
		return err
	}
	for path := range strings.Lines(out) {
		path = filepath.FromSlash(strings.TrimSpace(path))
		if !filepath.IsAbs(path) {
			path = filepath.Join(r.root, path)
		}
		if _, err := os.Stat(path); err == nil {
			return ErrBusy
		}
	}
	_, err = r.branch(ctx)
	return err
}

func (r *Repo) branch(ctx context.Context) (string, error) {
	out, err := r.git(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	var failed *Error
	if errors.As(err, &failed) && failed.Code == 1 {
		return "", ErrNoBranch
	}
	return strings.TrimSpace(out), err
}

// remote is where to push: "origin", or the only one there is.
func (r *Repo) remote(ctx context.Context) (string, error) {
	out, err := r.git(ctx, "remote")
	if err != nil {
		return "", err
	}
	names := strings.Fields(out)
	switch {
	case slices.Contains(names, "origin"):
		return "origin", nil
	case len(names) == 1:
		return names[0], nil
	}
	return "", ErrNoRemote
}

// HasRemote reports whether versions can be pushed.
func (r *Repo) HasRemote(ctx context.Context) (bool, error) {
	_, err := r.remote(ctx)
	if errors.Is(err, ErrNoRemote) {
		return false, nil
	}
	return err == nil, err
}

// Push sends saved versions to the remote. It never forces.
func (r *Repo) Push(ctx context.Context) error {
	if _, err := r.git(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		var failed *Error
		if errors.As(err, &failed) && failed.Code == 1 {
			return nil // no versions yet
		}
		return err
	}
	branch, err := r.branch(ctx)
	if err != nil {
		return err
	}
	args := []string{"push", "--quiet"}
	if _, err := r.git(ctx, "rev-parse", "--verify", "--quiet", "@{upstream}"); err != nil {
		remote, err := r.remote(ctx)
		if err != nil {
			return err
		}
		args = append(args, "--set-upstream", remote, branch)
	}
	_, err = r.git(ctx, args...)
	var failed *Error
	if errors.As(err, &failed) && (strings.Contains(failed.Output, "(fetch first)") || strings.Contains(failed.Output, "(non-fast-forward)")) {
		return ErrBehind
	}
	return err
}
