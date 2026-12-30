package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
	"github.com/harvey-withington/split-sink-1.0/app/internal/gitrepo"
	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// remember plays what a sync leaves behind: a memory of this folder.
func remember(t *testing.T, root, account, remotePath string) {
	t.Helper()
	sum := sha256.Sum256([]byte(account + "\n" + remotePath))
	private := (&project.Project{Root: root}).Private()
	write(t, filepath.Join(private, ".gitignore"), "*\n")
	write(t, filepath.Join(private, hex.EncodeToString(sum[:8])+".json"),
		`{"version": 1, "files": [{"path": "clip.bin", "size": 1}]}`)
	if !cloud.HasSynced(private, account, remotePath) {
		t.Fatal("this isn't how cloud remembers")
	}
}

func read(t *testing.T, elem ...string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		return "(none)"
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// twoPCs have the same project, cloned from the same online copy.
func twoPCs(t *testing.T) (one, two *Syncer, here, there, online string) {
	t.Helper()
	f := &fakeCloud{}
	one, two = start(t, f), start(t, f)
	online = t.TempDir()
	git(t, online, "init", "--quiet", "--bare")
	here = newProject(t, map[string]string{"assets": "personal"})
	write(t, filepath.Join(here, "log.txt"), "first\n")
	git(t, here, "init", "--quiet")
	git(t, here, "remote", "add", "origin", online)
	one.add(t, here)
	if got := one.syncNow(t, here); got.Status != Synced || got.Git != GitOnline {
		t.Fatalf("the first sync: %+v", got)
	}
	there = filepath.Join(t.TempDir(), "elsewhere")
	if err := gitrepo.Clone(t.Context(), online, there); err != nil {
		t.Fatal(err)
	}
	two.add(t, there)
	if got := two.syncNow(t, there); got.Status != Synced {
		t.Fatalf("the first sync of the clone: %+v", got)
	}
	return one, two, here, there, online
}

func TestSyncIsAllItTakes(t *testing.T) {
	t.Parallel()
	one, two, here, there, online := twoPCs(t)
	if got := git(t, here, "ls-files"); got != ".gitignore\n.split-sink/project.json\nlog.txt" {
		t.Errorf("in git: %q", got)
	}

	write(t, filepath.Join(there, "log.txt"), "first\nSo did I\n")
	two.Sync(there, "What I did", "")
	two.wait(t, there, settled)
	if got := git(t, online, "log", "-1", "--format=%s"); got != "What I did" {
		t.Errorf("the note: %q", got)
	}
	if one.syncNow(t, here); read(t, here, "log.txt") != "first\nSo did I\n" {
		t.Errorf("the change didn't arrive: %q", read(t, here, "log.txt"))
	}

	// Changed in both: the user chooses.
	write(t, filepath.Join(here, "log.txt"), "here\n")
	write(t, filepath.Join(there, "log.txt"), "there\n")
	one.syncNow(t, here)
	got := two.syncNow(t, there)
	if got.Status != Asking || len(got.Conflicts) != 1 || got.Conflicts[0].Path != "log.txt" || !got.LastSync.Before(got.Conflicts[0].There.Time.AddDate(1, 0, 0)) {
		t.Fatalf("no question: %+v", got)
	}
	two.Choose(there, "", []string{"log.txt"}, conflict.Both)
	if got := two.wait(t, there, settled); got.Status != Synced || len(got.Conflicts) != 0 {
		t.Errorf("after the answer: %+v", got)
	}
	one.syncNow(t, here)
	for _, root := range []string{here, there} {
		if a, b := read(t, root, "log.txt"), read(t, root, "log (from Git).txt"); a != "there\n" || b != "here\n" {
			t.Errorf("%s: %q %q", root, a, b)
		}
	}
	if len(two.askedOf(there).choices[""]) != 0 {
		t.Error("the answer would count for the next conflict")
	}
	count := git(t, here, "rev-list", "--count", "HEAD")
	if one.syncNow(t, here); git(t, here, "rev-list", "--count", "HEAD") != count {
		t.Error("a sync with nothing to do made a version")
	}
}

func TestEmptyFoldersReachTheOtherPC(t *testing.T) {
	t.Parallel()
	one, two, here, there, online := twoPCs(t)
	for _, folder := range []string{"plan", "assets/raw", "built/x"} {
		if err := os.MkdirAll(filepath.Join(here, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(here, "built", ".gitignore"), "*\n")
	one.syncNow(t, here)
	if got := two.syncNow(t, there); got.Status != Synced || missing(filepath.Join(there, "plan")) {
		t.Errorf("no plan: %+v", got)
	}
	if got := git(t, online, "ls-tree", "-r", "--name-only", "main"); strings.Contains(got, "built") || strings.Contains(got, "assets") {
		t.Errorf("in git: %q", got)
	}
	if read(t, here, "assets", "raw", ".gitkeep") == "(none)" {
		t.Error("nothing for Drive")
	}

	write(t, filepath.Join(there, "plan", "notes.txt"), "x")
	two.syncNow(t, there)
	one.syncNow(t, here)
	if read(t, here, "plan", "notes.txt") != "x" || read(t, here, "plan", ".gitkeep") != "(none)" {
		t.Error("the file didn't replace the .gitkeep")
	}
	if err := os.RemoveAll(filepath.Join(here, "plan")); err != nil {
		t.Fatal(err)
	}
	one.syncNow(t, here)
	two.syncNow(t, there)
	if !missing(filepath.Join(there, "plan")) {
		t.Error("the deleted folder is still there")
	}
}

func TestCloudFolderLeavesGit(t *testing.T) {
	t.Parallel()
	one, two, here, there, online := twoPCs(t)
	// As if the folder had been in git before it was sent to the cloud.
	git(t, here, "add", "--force", "assets")
	git(t, here, "commit", "--quiet", "-m", "assets")
	git(t, here, "push", "--quiet")
	git(t, there, "pull", "--quiet")
	remember(t, there, "personal", "Split Sink/video/assets")

	// Not while something is left to upload.
	f := one.cloud.(*fakeCloud)
	f.play = func(context.Context, int, cloud.Job) (cloud.Result, error) {
		return cloud.Result{InUse: []string{"clip.bin"}}, nil
	}
	if got := one.syncNow(t, here); got.Status != WillRetry || got.Folders[0].Tracked != 1 {
		t.Errorf("not all of it is in the cloud: %+v", got)
	}
	f.play = nil
	if got := one.syncNow(t, here); got.Status != Synced || got.Folders[0].Tracked != 0 {
		t.Errorf("still in git: %+v", got)
	}
	if read(t, here, "assets", "clip.bin") != "x" || strings.Contains(git(t, online, "ls-tree", "-r", "--name-only", "main"), "assets") {
		t.Error("the file here is gone, or git online still has it")
	}

	// On the other PC git deletes the files. That isn't the user's doing.
	got := two.syncNow(t, there)
	if got.Status != Synced || read(t, there, "assets", "clip.bin") != "(none)" {
		t.Errorf("the other PC: %+v", got)
	}
	if cloud.HasSynced((&project.Project{Root: there}).Private(), "personal", "Split Sink/video/assets") {
		t.Error("the files that git took away would be deleted in Drive")
	}
}

func TestFolderOnThisPCOnlyLeavesGitWhenAsked(t *testing.T) {
	t.Parallel()
	s := start(t, &fakeCloud{})
	// In a bigger repository.
	top := t.TempDir()
	root := filepath.Join(top, "sub")
	write(t, filepath.Join(root, "cache", "big.tmp"), "x")
	git(t, top, "init", "--quiet")
	git(t, top, "add", ".")
	git(t, top, "commit", "--quiet", "-m", "one")
	write(t, filepath.Join(top, "other.txt"), "x")
	git(t, top, "add", "other.txt")
	if err := s.Edit(t.Context(), root, func(p *project.Project) error { return p.SetRoute("cache", project.Nowhere, "") }); err != nil {
		t.Fatal(err)
	}
	if got := s.syncNow(t, root); got.Status != Synced || got.Git != GitLocal || got.Folders[0].Tracked != 1 {
		t.Errorf("without being asked: %+v", got)
	}
	s.StopTracking(root, "cache")
	if got := s.wait(t, root, settled); got.Status != Synced || got.Folders[0].Tracked != 0 {
		t.Errorf("when asked: %+v", got)
	}
	if got := git(t, top, "ls-tree", "-r", "--name-only", "HEAD"); got != "sub/.gitignore\nsub/.split-sink/project.json" {
		t.Errorf("in git: %q", got)
	}
	if read(t, root, "cache", "big.tmp") != "x" || git(t, top, "status", "--porcelain") != "A  other.txt" {
		t.Errorf("left: %q", git(t, top, "status", "--porcelain"))
	}
}

func TestGitTroubleDoesntStopTheCloud(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	if got := s.syncNow(t, root); got.Status != Synced || got.Git != GitNone {
		t.Errorf("without git: %+v", got)
	}
	git(t, root, "init", "--quiet")
	git(t, root, "remote", "add", "origin", filepath.Join(t.TempDir(), "gone"))
	write(t, filepath.Join(root, "big.mov"), "")
	if err := os.Truncate(filepath.Join(root, "big.mov"), gitrepo.GitHubLimit+1); err != nil {
		t.Fatal(err)
	}
	got := s.syncNow(t, root)
	if got.Status != Failed || len(got.Problems) != 1 || got.Folders[0].Status != Synced || !slices.Equal(got.TooLarge, []string{"big.mov"}) {
		t.Errorf("the online copy is gone: %+v", got)
	}
	if git(t, root, "rev-list", "--count", "HEAD") != "1" {
		t.Error("no version on this PC")
	}
}

func TestDriveTroubleDoesntStopGit(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{exists: func() error { return cloud.ErrSignInAgain }}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	git(t, root, "init", "--quiet")
	s.add(t, root)
	got := s.syncNow(t, root)
	if got.Status != Failed || len(got.Problems) != 0 || got.Folders[0].Problem == nil || got.Folders[0].Problem.Code != SignIn {
		t.Errorf("got %+v", got)
	}
	if git(t, root, "rev-list", "--count", "HEAD") != "1" || len(f.jobs) != 0 {
		t.Error("git wasn't synced, or a folder without a name was")
	}
}

func TestCloudQuestions(t *testing.T) {
	t.Parallel()
	question := []conflict.File{{Path: "a.txt"}, {Path: "b.txt"}}
	f := &fakeCloud{play: func(_ context.Context, _ int, job cloud.Job) (r cloud.Result, err error) {
		for _, file := range question {
			if job.Choices[file.Path] == "" {
				r.Conflicts = append(r.Conflicts, file)
			}
		}
		return r, nil
	}}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	if got := s.syncNow(t, root); got.Status != Asking || !reflect.DeepEqual(got.Folders[0].Conflicts, question) {
		t.Errorf("got %+v", got)
	}
	s.SetPaused(true)
	s.Choose(root, "assets", []string{"a.txt"}, conflict.Here)
	if got := s.Projects()[0]; !reflect.DeepEqual(got.Folders[0].Conflicts, question[1:]) {
		t.Errorf("an answered question is still there: %+v", got)
	}
	s.SetPaused(false)
	if got := s.wait(t, root, settled); got.Status != Asking || !reflect.DeepEqual(got.Folders[0].Conflicts, question[1:]) {
		t.Errorf("after the first answer: %+v", got)
	}
	question = nil
	s.Choose(root, "assets", []string{"b.txt"}, conflict.There)
	if got := s.wait(t, root, settled); got.Status != Synced {
		t.Errorf("after the second: %+v", got)
	}
	if want := (map[string]conflict.Choice{"b.txt": conflict.There}); !reflect.DeepEqual(f.jobs[2].Choices, want) {
		t.Errorf("choices: %v", f.jobs[2].Choices)
	}
}

func TestFolderThatIsGone(t *testing.T) {
	t.Parallel()
	f := &fakeCloud{}
	s := start(t, f)
	root := newProject(t, map[string]string{"assets": "personal"})
	s.add(t, root)
	s.syncNow(t, root)
	if err := os.RemoveAll(filepath.Join(root, "assets")); err != nil {
		t.Fatal(err)
	}
	// Never synced from here, as after a clone: it is downloaded.
	if got := s.syncNow(t, root); got.Status != Synced || len(f.jobs) != 2 {
		t.Errorf("a clone: %+v", got)
	}
	remember(t, root, "personal", "Split Sink/video/assets")
	if got := s.syncNow(t, root); got.Status != Failed || got.Folders[0].Problem.Code != FolderMissing || len(f.jobs) != 2 {
		t.Errorf("deleted or renamed: %+v", got)
	}
	for _, answer := range []Answer{Restore, Delete} {
		s.Settle(root, "assets", answer)
		if got := s.wait(t, root, settled); got.Status != Synced {
			t.Errorf("%s: %+v", answer, got)
		}
		if job := f.jobs[len(f.jobs)-1]; job.Restore != (answer == Restore) || job.Delete != (answer == Delete) {
			t.Errorf("%s: %+v", answer, job)
		}
	}
	// The answer was for once.
	if got := s.syncNow(t, root); got.Status != Failed {
		t.Errorf("not asked again: %+v", got)
	}
}

func TestChangesAndRename(t *testing.T) {
	t.Parallel()
	s := start(t, &fakeCloud{})
	root := filepath.Join(t.TempDir(), "plain")
	write(t, filepath.Join(root, "cache", "big.tmp"), "x")
	write(t, filepath.Join(root, "notes.txt"), "x")
	if c, err := s.Changes(t.Context(), root); err != nil || c.Repo {
		t.Errorf("no repository: %+v %v", c, err)
	}
	git(t, root, "init", "--quiet")
	if err := s.Edit(t.Context(), root, func(p *project.Project) error { return p.SetRoute("cache", project.Nowhere, "") }); err != nil {
		t.Fatal(err)
	}
	if list := s.Projects(); len(list) != 1 || len(list[0].Folders) != 1 || list[0].Status != Idle {
		t.Errorf("listed before a sync: %+v", list)
	}
	if c, err := s.Changes(t.Context(), root); err != nil || !c.Repo || c.Online != "" || len(c.Files) != 3 {
		t.Errorf("changes: %+v %v", c, err)
	}
	s.syncNow(t, root)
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

func TestNoIdentity(t *testing.T) {
	if got := problemOf(errors.Join(gitrepo.ErrNoIdentity)); got.Code != NoIdentity {
		t.Errorf("got %+v", got)
	}
}
