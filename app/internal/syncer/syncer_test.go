package syncer

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// Tests use their own git settings, not the developer's.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "syncer-test")
	if err != nil {
		panic(err)
	}
	config := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(config, []byte("[user]\n\tname = Test\n\temail = test@example.com\n[init]\n\tdefaultBranch = main\n"), 0o644); err != nil {
		panic(err)
	}
	os.Setenv("GIT_CONFIG_GLOBAL", config)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	os.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// fakeCloud records what it is asked. Copying itself is tested in cloud.
type fakeCloud struct {
	mu      sync.Mutex
	folders map[string]bool // "account:path"
	jobs    []cloud.Copy
	exists  func() // called by Exists
	// upload plays the nth upload, counted from 1; nil means it works.
	upload func(ctx context.Context, n int, job cloud.Copy) (cloud.Left, error)
	// download does the same for downloads.
	downloads []cloud.Copy
	download  func(ctx context.Context, n int, job cloud.Copy) ([]string, error)
}

func (f *fakeCloud) Upload(ctx context.Context, job cloud.Copy, report func(cloud.Progress)) (cloud.Left, error) {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	n, play := len(f.jobs), f.upload
	f.mu.Unlock()
	report(cloud.Progress{Files: 1, TotalFiles: 1})
	if play == nil {
		return cloud.Left{}, nil
	}
	return play(ctx, n, job)
}

func (f *fakeCloud) Download(ctx context.Context, job cloud.Copy, report func(cloud.Progress)) ([]string, error) {
	f.mu.Lock()
	f.downloads = append(f.downloads, job)
	n, play := len(f.downloads), f.download
	f.mu.Unlock()
	report(cloud.Progress{Files: 1, TotalFiles: 1})
	if play == nil {
		return nil, nil
	}
	return play(ctx, n, job)
}

func (f *fakeCloud) Exists(_ context.Context, account, remotePath string) (bool, error) {
	if f.exists != nil {
		f.exists()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.folders[account+":"+remotePath], nil
}

func (f *fakeCloud) MakeFolder(_ context.Context, account, remotePath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.folders[account+":"+remotePath] = true
	return nil
}

func (f *fakeCloud) remotes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, job := range f.jobs {
		out = append(out, job.Account+":"+job.RemotePath)
	}
	return out
}

func start(t *testing.T, f *fakeCloud) *Syncer {
	t.Helper()
	if f.folders == nil {
		f.folders = map[string]bool{}
	}
	s, err := Open(t.TempDir(), f, func() {})
	if err != nil {
		t.Fatal(err)
	}
	s.waits = []time.Duration{0, 0}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return s
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newProject makes a project called video with a file in each cloud folder.
func newProject(t *testing.T, accounts map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "video")
	p := project.New(root)
	for folder, account := range accounts {
		write(t, filepath.Join(root, folder, "clip.bin"), "x")
		if err := p.SetRoute(folder, project.Cloud, account); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	return root
}

func (s *Syncer) add(t *testing.T, root string) {
	t.Helper()
	if err := s.Add(root); err != nil {
		t.Fatal(err)
	}
}

// wait returns root's state once ready says so.
func (s *Syncer) wait(t *testing.T, root string, ready func(Project) bool) Project {
	t.Helper()
	var last Project
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		for _, p := range s.Projects() {
			if p.Root == root {
				last = p
				if ready(p) {
					return p
				}
			}
		}
	}
	t.Fatalf("timed out; the project is %+v", last)
	return last
}

func settled(p Project) bool {
	return p.Status != Queued && p.Status != Syncing && p.Status != Downloading && p.Status != Idle
}

func (s *Syncer) syncNow(t *testing.T, root string) Project {
	t.Helper()
	s.Sync(root)
	return s.wait(t, root, settled)
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestTwoAccountsAndLastSync(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal", "audio": "work"})
	s.add(t, root)
	got := s.syncNow(t, root)
	if got.Status != Synced || got.LastSync.IsZero() || len(got.Problems) != 0 {
		t.Errorf("got %+v", got)
	}
	want := map[string]bool{"personal:Split Sink/video/assets": true, "work:Split Sink/video/audio": true}
	sent := map[string]bool{}
	for _, remote := range f.remotes() {
		sent[remote] = true
	}
	if !reflect.DeepEqual(sent, want) || !reflect.DeepEqual(f.folders, want) {
		t.Errorf("sent %v, folders %v", sent, f.folders)
	}
	for _, job := range f.jobs {
		if !strings.HasPrefix(job.Previous, "Split Sink/_previous/video/") {
			t.Errorf("old versions go to %q", job.Previous)
		}
	}

	again, err := Open(s.dir, f, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if list := again.Projects(); len(list) != 1 || !list[0].LastSync.Equal(got.LastSync) || list[0].Name != "video" || list[0].Status != Idle {
		t.Errorf("after a restart: %+v", list)
	}
}

func TestSameNameGetsItsOwnDriveFolder(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	for range 2 {
		root := newProject(t, map[string]string{"assets": "personal"})
		s.add(t, root)
		s.syncNow(t, root)
		s.syncNow(t, root) // and keeps it
	}
	want := []string{
		"personal:Split Sink/video/assets", "personal:Split Sink/video/assets",
		"personal:Split Sink/video (2)/assets", "personal:Split Sink/video (2)/assets",
	}
	if got := f.remotes(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestCopiedAndMovedProjects(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	first := s.syncNow(t, root)

	twin := filepath.Join(t.TempDir(), "twin")
	if err := os.CopyFS(twin, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(twin); problemOf(err).Code != Copied {
		t.Errorf("a copy was accepted: %v", err)
	}
	p, err := project.Load(twin)
	if err != nil {
		t.Fatal(err)
	}
	p.Separate()
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	s.add(t, twin)
	s.syncNow(t, twin)
	if got := f.remotes(); got[len(got)-1] != "personal:Split Sink/video (2)/assets" {
		t.Errorf("the separated copy went to %q", got)
	}

	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.CopyFS(moved, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if got := s.syncNow(t, root); got.Status != Failed || got.Problems[0].Code != ProjectMissing {
		t.Errorf("a project that has gone: %+v", got)
	}
	s.add(t, moved)
	list := s.Projects()
	if len(list) != 2 {
		t.Fatalf("the old place is still listed: %+v", list)
	}
	for _, p := range list {
		if p.Root == moved && !p.LastSync.Equal(first.LastSync) {
			t.Errorf("the last sync was lost: %+v", p)
		}
	}
}

func TestOneFoldersTroubleDoesntStopTheOthers(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{upload: func(_ context.Context, _ int, job cloud.Copy) (cloud.Left, error) {
		switch job.Account {
		case "expired":
			return cloud.Left{}, cloud.ErrSignInAgain
		case "busy":
			return cloud.Left{InUse: []string{"clip.bin"}}, nil
		}
		return cloud.Left{}, nil
	}}
	s := start(t, f)
	root := newProject(t, map[string]string{"a": "expired", "b": "busy", "c": "personal", "d": "personal"})
	if err := os.RemoveAll(filepath.Join(root, "d")); err != nil {
		t.Fatal(err)
	}
	s.add(t, root)
	got := s.syncNow(t, root)
	if got.Status != Failed || !got.LastSync.IsZero() {
		t.Errorf("project: %+v", got)
	}
	status, code := map[string]Status{}, map[string]Code{}
	for _, folder := range got.Folders {
		status[folder.Path] = folder.Status
		if folder.Problem != nil {
			code[folder.Path] = folder.Problem.Code
		}
	}
	if want := (map[string]Status{"a": Failed, "b": WillRetry, "c": Synced, "d": Failed}); !reflect.DeepEqual(status, want) {
		t.Errorf("status: %v", status)
	}
	if want := (map[string]Code{"a": SignIn, "d": FolderMissing}); !reflect.DeepEqual(code, want) {
		t.Errorf("problems: %v", code)
	}
}

func TestNetworkTroubleIsRepeated(t *testing.T) {
	t.Parallel()
	offline := &net.OpError{Op: "dial", Err: errors.New("no network")}
	for name, test := range map[string]struct {
		failures int
		err      error
		uploads  int
		status   Status
	}{
		"comes back":  {2, offline, 3, Synced},
		"stays away":  {9, offline, 3, Failed},
		"not network": {9, os.ErrPermission, 1, Failed},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeCloud{upload: func(_ context.Context, n int, _ cloud.Copy) (cloud.Left, error) {
				if n <= test.failures {
					return cloud.Left{}, test.err
				}
				return cloud.Left{}, nil
			}}
			s := start(t, f)
			root := newProject(t, map[string]string{"assets": "personal"})
			s.add(t, root)
			got := s.syncNow(t, root)
			if got.Status != test.status || len(f.jobs) != test.uploads {
				t.Errorf("%d uploads, %+v", len(f.jobs), got)
			}
			previous := map[string]bool{}
			for _, job := range f.jobs {
				previous[job.Previous] = true
			}
			if len(previous) != len(f.jobs) {
				t.Errorf("a folder for old versions was used twice: %v", previous)
			}
		})
	}
}

func TestQueueAndPause(t *testing.T) {
	t.Parallel()
	started, release := make(chan string, 10), make(chan struct{})
	f := &fakeCloud{upload: func(ctx context.Context, _ int, job cloud.Copy) (cloud.Left, error) {
		started <- job.Account
		select {
		case <-release:
			return cloud.Left{}, nil
		case <-ctx.Done():
			return cloud.Left{}, ctx.Err()
		}
	}}
	s := start(t, f)
	one, two := newProject(t, map[string]string{"assets": "one"}), newProject(t, map[string]string{"assets": "two"})
	s.add(t, one)
	s.add(t, two)
	next := func(want string) {
		t.Helper()
		select {
		case got := <-started:
			if got != want {
				t.Fatalf("%q started, not %q", got, want)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%q didn't start", want)
		}
	}
	s.Sync(one)
	next("one")
	s.Sync(two)
	s.Sync(two)
	s.Sync(one) // while it runs: once more, afterwards

	s.SetPaused(true)
	got := s.wait(t, one, func(p Project) bool { return p.Status == Queued })
	if len(got.Problems) != 0 {
		t.Errorf("pausing was reported as a problem: %+v", got)
	}
	select {
	case account := <-started:
		t.Errorf("%q started while paused", account)
	case <-time.After(100 * time.Millisecond):
	}
	s.SetPaused(false)
	// "one" was already queued again behind "two".
	next("two")
	release <- struct{}{}
	next("one")
	release <- struct{}{}
	s.wait(t, one, settled)
	if len(started) != 0 || len(f.jobs) != 3 {
		t.Errorf("%d uploads", len(f.jobs))
	}
}

func TestGitDuringSync(t *testing.T) {
	t.Parallel()
	var broken bool
	f := &fakeCloud{upload: func(context.Context, int, cloud.Copy) (cloud.Left, error) {
		if broken {
			return cloud.Left{InUse: []string{"clip.bin"}}, nil
		}
		return cloud.Left{}, nil
	}}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	online := t.TempDir()
	git(t, online, "init", "--quiet", "--bare")
	git(t, root, "init", "--quiet")
	git(t, root, "remote", "add", "origin", online)
	git(t, root, "add", ".")
	git(t, root, "commit", "--quiet", "-m", "one")
	s.add(t, root)

	got := s.syncNow(t, root)
	if got.Status != Synced || got.Folders[0].Tracked != 1 {
		t.Errorf("first sync: %+v", got)
	}
	if git(t, online, "rev-parse", "main") != git(t, root, "rev-parse", "HEAD") {
		t.Error("the saved version wasn't pushed")
	}
	if status := git(t, root, "status", "--porcelain"); !strings.Contains(status, ".gitignore") || strings.Contains(status, "assets") {
		t.Errorf("status: %s", status)
	}

	// Not everything is in the cloud, so it stays in git.
	broken = true
	s.StopTracking(root, "assets")
	if got := s.wait(t, root, settled); got.Status != WillRetry || got.Folders[0].Tracked != 1 {
		t.Errorf("untracked before it was uploaded: %+v", got)
	}
	broken = false
	if got := s.syncNow(t, root); got.Folders[0].Tracked != 1 {
		t.Errorf("untracked without being asked again: %+v", got)
	}
	s.StopTracking(root, "assets")
	if got := s.wait(t, root, settled); got.Status != Synced || got.Folders[0].Tracked != 0 {
		t.Errorf("still tracked: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(root, "assets", "clip.bin")); err != nil {
		t.Errorf("the local file: %v", err)
	}
	if n := git(t, root, "rev-list", "--count", "HEAD"); n != "1" {
		t.Errorf("syncing made a commit: %s", n)
	}
}

func TestForget(t *testing.T) {
	t.Parallel()
	s := start(t, &fakeCloud{})
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	if err := s.Forget(strings.ToUpper(root)); err != nil || len(s.Projects()) != 0 {
		t.Errorf("%v %+v", err, s.Projects())
	}
}

// Asking Drive takes seconds, in which the folders must not vanish.
func TestFoldersStayListedWhileSyncStarts(t *testing.T) {
	t.Parallel()
	asked, answer := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f := &fakeCloud{exists: func() {
		once.Do(func() { close(asked); <-answer })
	}}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal", "audio": "work"})
	if err := s.Edit(t.Context(), root, func(p *project.Project) error { return p.SetRoute("cache", project.Nowhere, "") }); err != nil {
		t.Fatal(err)
	}
	s.Sync(root)
	<-asked
	during := s.Projects()[0]
	close(answer)
	status, syncing := map[string]Status{}, 0
	for _, folder := range during.Folders {
		status[folder.Path] = folder.Status
		if folder.Status == Syncing {
			syncing++
		}
	}
	if during.Status != Syncing || len(status) != 3 || syncing != 1 || status["cache"] != Idle {
		t.Errorf("while it starts: %+v", during)
	}
	if got := s.wait(t, root, settled); got.Status != Synced {
		t.Errorf("afterwards: %+v", got)
	}

	// The project file can't be read: the folders stay, and none is left waiting.
	write(t, filepath.Join(root, ".split-sink", "project.json"), "{")
	got := s.syncNow(t, root)
	if got.Status != Failed || len(got.Folders) != 3 {
		t.Errorf("unreadable: %+v", got)
	}
	for _, folder := range got.Folders {
		if folder.Status == Queued || folder.Status == Syncing {
			t.Errorf("%s was left %s", folder.Path, folder.Status)
		}
	}
}

// A folder added while a sync is choosing Drive folders must not be lost.
func TestEditDuringSync(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	write(t, filepath.Join(root, "audio", "a.wav"), "x")
	s.add(t, root)
	var once sync.Once
	f.exists = func() {
		once.Do(func() {
			err := s.Edit(t.Context(), root, func(p *project.Project) error { return p.SetRoute("audio", project.Cloud, "work") })
			if err != nil {
				t.Error(err)
			}
		})
	}
	if got := s.syncNow(t, root); got.Status != Synced || len(got.Folders) != 2 {
		t.Errorf("got %+v", got)
	}
	want := map[string]bool{"personal:Split Sink/video/assets": true, "work:Split Sink/video/audio": true}
	if !reflect.DeepEqual(f.folders, want) {
		t.Errorf("folders %v", f.folders)
	}
}

func TestEditAndSaveVersion(t *testing.T) {
	t.Parallel()
	s := start(t, &fakeCloud{})
	root := filepath.Join(t.TempDir(), "plain")
	write(t, filepath.Join(root, "cache", "big.tmp"), "x")
	write(t, filepath.Join(root, "notes.txt"), "x")
	if v, err := s.Version(t.Context(), root); err != nil || v.Repo {
		t.Errorf("no repository: %+v %v", v, err)
	}
	git(t, root, "init", "--quiet")
	err := s.Edit(t.Context(), root, func(p *project.Project) error { return p.SetRoute("cache", project.Nowhere, "") })
	if err != nil {
		t.Fatal(err)
	}
	if list := s.Projects(); len(list) != 1 || len(list[0].Folders) != 1 || list[0].Status != Idle {
		t.Errorf("listed before a sync: %+v", list)
	}
	v, err := s.Version(t.Context(), root)
	if err != nil || !v.Repo || v.Remote || len(v.Changes) != 3 {
		t.Errorf("changes: %+v %v", v, err)
	}
	if saved, _, err := s.SaveVersion(t.Context(), root, "first"); err != nil || !saved {
		t.Errorf("save: %v %v", saved, err)
	}
	if got := git(t, root, "ls-files"); got != ".gitignore\n.split-sink/project.json\nnotes.txt" {
		t.Errorf("in git: %q", got)
	}
	// Renamed: it is found again under its new name.
	if err := os.Rename(filepath.Join(root, "cache"), filepath.Join(root, "temp")); err != nil {
		t.Fatal(err)
	}
	if err := s.Edit(t.Context(), root, func(p *project.Project) error { return p.MoveRoute("cache", "temp") }); err != nil {
		t.Fatal(err)
	}
	if got := git(t, root, "status", "--porcelain", "--untracked-files=all"); strings.Contains(got, "temp") {
		t.Errorf("the renamed folder shows up in git: %q", got)
	}
}
