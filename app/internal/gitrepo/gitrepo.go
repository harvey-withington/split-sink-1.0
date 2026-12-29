// Package gitrepo runs the installed Git for Windows on a project: its ignore
// rules, untracking, saving versions and pushing. It knows nothing of the UI.
package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

var (
	// ErrGitMissing means Git for Windows isn't installed.
	ErrGitMissing = errors.New("Git for Windows isn't installed")
	// ErrNotRepo means the project folder isn't in a git repository.
	ErrNotRepo = errors.New("this folder isn't in a git repository")
)

// outputPatience is how long to wait for the last output after git has ended.
const outputPatience = 3 * time.Second

// Error is a git command that failed.
type Error struct {
	Code   int
	Output string // what git said
}

func (e *Error) Error() string {
	if e.Output == "" {
		return "git failed"
	}
	return e.Output
}

// Repo is a project folder in a git repository. The repository may start
// higher up; everything here is limited to the project folder.
type Repo struct {
	exe    string
	root   string
	prefix string // root's path from the top of the repository: "" or "a/b/"
	index  string // another file for git's index, if set
}

// Open finds the repository root is in, or fails with ErrNotRepo.
func Open(ctx context.Context, root string) (*Repo, error) {
	exe, err := findGit()
	if err != nil {
		return nil, err
	}
	r := &Repo{exe: exe, root: root}
	out, err := r.git(ctx, "rev-parse", "--show-prefix")
	var failed *Error
	if errors.As(err, &failed) && strings.Contains(failed.Output, "not a git repository") {
		return nil, ErrNotRepo
	}
	if err != nil {
		return nil, err
	}
	r.prefix = strings.TrimSuffix(out, "\n")
	return r, nil
}

// Init makes root a git repository.
func Init(ctx context.Context, root string) (*Repo, error) {
	exe, err := findGit()
	if err != nil {
		return nil, err
	}
	if _, err := (&Repo{exe: exe, root: root}).git(ctx, "init", "--quiet"); err != nil {
		return nil, err
	}
	return Open(ctx, root)
}

// findGit looks on PATH, then where the installer puts git: a PATH changed
// after the app started isn't seen.
func findGit() (string, error) {
	if exe, err := exec.LookPath("git.exe"); err == nil {
		return exe, nil
	}
	for _, base := range []string{os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		exe := filepath.Join(base, "Git", "cmd", "git.exe")
		if info, err := os.Stat(exe); err == nil && !info.IsDir() {
			return exe, nil
		}
	}
	return "", ErrGitMissing
}

// git runs a command in the project folder and returns its output.
func (r *Repo) git(ctx context.Context, args ...string) (string, error) {
	return r.gitInput(ctx, "", args...)
}

func (r *Repo) gitInput(ctx context.Context, input string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, r.exe, args...)
	cmd.Dir = r.root
	cmd.Env = environment()
	if r.index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+r.index)
	}
	cmd.Stdin = strings.NewReader(input)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// Programs that git started can outlive it and hold on to its output.
	cmd.WaitDelay = outputPatience
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // git itself had finished, and well
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		output := strings.TrimSpace(stderr.String())
		if output == "" {
			output = strings.TrimSpace(stdout.String())
		}
		return "", &Error{Code: exit.ExitCode(), Output: output}
	}
	return stdout.String(), err
}

// environment is ours, without settings that would point git at another
// repository, and with English messages, as some are recognised here.
func environment() []string {
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		return name == "GIT_DIR" || name == "GIT_WORK_TREE" || name == "GIT_INDEX_FILE" || name == "GIT_PREFIX"
	})
	return append(env,
		"LC_ALL=C",
		// There is no terminal to ask in. Git's own sign-in window still works.
		"GIT_TERMINAL_PROMPT=0",
		// Looking at a repository doesn't lock it against other programs.
		"GIT_OPTIONAL_LOCKS=0",
	)
}

// Folder names are passed with --literal-pathspecs, so "[raw]" is a folder and
// not a pattern.

// Tracked counts the files git tracks in folder.
func (r *Repo) Tracked(ctx context.Context, folder string) (int, error) {
	out, err := r.git(ctx, "--literal-pathspecs", "ls-files", "-z", "--", folder)
	return strings.Count(out, "\x00"), err
}

// Untrack takes folder out of git and keeps the files on this PC. Other PCs
// lose their copies when they pull the change, so the folder must be safely in
// the cloud first. The change still has to be saved as a version.
func (r *Repo) Untrack(ctx context.Context, folder string) error {
	n, err := r.Tracked(ctx, folder)
	if err != nil || n == 0 {
		return err
	}
	ctx = context.WithoutCancel(ctx) // stopping git here could leave its index locked
	// Without --force: git refuses if a staged version exists nowhere else.
	_, err = r.git(ctx, "--literal-pathspecs", "rm", "-r", "--cached", "--quiet", "--", folder)
	return err
}
