package gitrepo

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Tests use their own git settings, not the developer's.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gitrepo-test")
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

func newRepo(t *testing.T) *Repo {
	t.Helper()
	r, err := Init(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *Repo) write(t *testing.T, path, content string) {
	t.Helper()
	full := filepath.Join(r.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (r *Repo) must(t *testing.T, args ...string) string {
	t.Helper()
	out, err := r.git(t.Context(), args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(out)
}

func (r *Repo) save(t *testing.T) {
	t.Helper()
	if _, err := r.Save(t.Context(), "a version"); err != nil {
		t.Fatal(err)
	}
}

func (r *Repo) changes(t *testing.T) map[string]ChangeKind {
	t.Helper()
	list, err := r.Changes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]ChangeKind{}
	for _, c := range list {
		out[c.Path] = c.Kind
	}
	return out
}

func TestWithBlock(t *testing.T) {
	const block = blockStart + "\n/a/\n/b/\n" + blockEnd + "\n"
	folders := []string{"b", "a"}
	for name, tc := range map[string]struct {
		text    string
		folders []string
		atEnd   bool
		want    string
	}{
		"new file":            {"", folders, false, block},
		"after other lines":   {"*.log\n", folders, false, "*.log\n" + block},
		"no final line break": {"*.log", folders, false, "*.log\n" + block},
		"in place":            {"x\n" + blockStart + "\n/old/\n" + blockEnd + "\ny", folders, false, "x\n" + block + "y"},
		"moved to the end":    {"x\n" + block + "y\n", folders, true, "x\ny\n" + block},
		"unchanged":           {"x\n" + block + "\n\ny  \n", folders, false, "x\n" + block + "\n\ny  \n"},
		"removed":             {"x\n" + block + "y\n", nil, false, "x\ny\n"},
		"nothing to do":       {"x", nil, false, "x"},
		"Windows line breaks": {"x\r\n", folders, false, "x\r\n" + strings.ReplaceAll(block, "\n", "\r\n")},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := withBlock(tc.text, tc.folders, tc.atEnd); err != nil || got != tc.want {
				t.Errorf("got %q, %v\nwant %q", got, err, tc.want)
			}
		})
	}
	for name, text := range map[string]string{
		"no end":     blockStart + "\n/a/\nmine\n",
		"no start":   "mine\n" + blockEnd + "\n",
		"two blocks": block + block,
		"backwards":  blockEnd + "\n" + blockStart + "\n",
	} {
		if got, err := withBlock(text, folders, false); !errors.Is(err, ErrIgnoreBlock) {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

func TestIgnoreHidesOddlyNamedFolders(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	folders := []string{"assets", "[raw] clips", "#cache", "!keep", "été 日本", "deep/er/proxies", "a & b {1}"}
	for _, folder := range folders {
		r.write(t, folder+"/file.bin", "x")
	}
	// Names a sloppy pattern would hide too.
	r.write(t, "r clips/file.txt", "x")
	r.write(t, "sub/assets/file.txt", "x")
	if err := r.Ignore(t.Context(), folders); err != nil {
		t.Fatal(err)
	}
	want := map[string]ChangeKind{".gitignore": Added, "r clips/file.txt": Added, "sub/assets/file.txt": Added}
	if got := r.changes(t); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestIgnoreBeatsALaterLine(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	if err := r.Ignore(t.Context(), []string{"assets"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.root, ".gitignore")
	raw, _ := os.ReadFile(path)
	r.write(t, ".gitignore", string(raw)+"!/assets/\n")
	if err := r.Ignore(t.Context(), []string{"assets"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if want := "!/assets/\n" + string(raw); string(got) != want {
		t.Errorf("got %q", got)
	}
}

func TestUntrackKeepsLocalFiles(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(t, "[raw]/clip.bin", "footage")
	r.write(t, "r/notes.txt", "keep me in git")
	r.save(t)
	if n, err := r.Tracked(t.Context(), "[raw]"); err != nil || n != 1 {
		t.Fatalf("tracked: %d %v", n, err)
	}
	if err := r.Ignore(t.Context(), []string{"[raw]"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Untrack(t.Context(), "[raw]"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(r.root, "[raw]", "clip.bin")); err != nil || string(got) != "footage" {
		t.Errorf("the local file: %q %v", got, err)
	}
	if got, want := r.changes(t), (map[string]ChangeKind{".gitignore": Added, "[raw]/clip.bin": Deleted}); !reflect.DeepEqual(got, want) {
		t.Errorf("before saving: %v", got)
	}
	r.save(t)
	if got := r.changes(t); len(got) != 0 {
		t.Errorf("after saving: %v", got)
	}
	if got := r.must(t, "ls-files"); got != ".gitignore\nr/notes.txt" {
		t.Errorf("tracked: %q", got)
	}
	if err := r.Untrack(t.Context(), "[raw]"); err != nil {
		t.Errorf("a second time: %v", err)
	}
}

func TestChangesAndSave(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(t, "edit.txt", "1")
	r.write(t, "delete.txt", "1")
	r.save(t)
	if _, err := r.Save(t.Context(), "again"); !errors.Is(err, ErrNothingToSave) {
		t.Errorf("nothing changed: %v", err)
	}
	r.write(t, "edit.txt", "12")
	r.write(t, "new folder/été.txt", "123")
	r.write(t, "gone.txt", "1")
	r.must(t, "add", "gone.txt")
	for _, name := range []string{"delete.txt", "gone.txt"} {
		if err := os.Remove(filepath.Join(r.root, name)); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]ChangeKind{"edit.txt": Modified, "delete.txt": Deleted, "new folder/été.txt": Added}
	if got := r.changes(t); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	const note = "# été: \"quotes\" & more"
	if _, err := r.Save(t.Context(), note); err != nil {
		t.Fatal(err)
	}
	if got := r.must(t, "log", "-1", "--format=%B"); got != note {
		t.Errorf("note: %q", got)
	}
}

func TestSaveRefusesUnsafeStates(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(t, "a.txt", "base\n")
	r.save(t)
	r.must(t, "checkout", "-q", "-b", "other")
	r.write(t, "a.txt", "theirs\n")
	r.save(t)
	r.must(t, "checkout", "-q", "main")
	r.write(t, "a.txt", "ours\n")
	r.save(t)
	if _, err := r.git(t.Context(), "merge", "other"); err == nil {
		t.Fatal("expected a conflict")
	}
	if _, err := r.Save(t.Context(), "x"); !errors.Is(err, ErrBusy) {
		t.Errorf("in a conflict: %v", err)
	}
	if _, err := r.Changes(t.Context()); !errors.Is(err, ErrBusy) {
		t.Errorf("listing a conflict: %v", err)
	}
	r.must(t, "merge", "--abort")
	r.must(t, "checkout", "-q", "--detach")
	r.write(t, "a.txt", "lost?\n")
	if _, err := r.Save(t.Context(), "x"); !errors.Is(err, ErrNoBranch) {
		t.Errorf("on no branch: %v", err)
	}
}

func TestProjectInsideABiggerRepo(t *testing.T) {
	t.Parallel()
	top := newRepo(t)
	top.write(t, "outside.txt", "1")
	top.write(t, "videos/one/inside.txt", "1")
	top.must(t, "add", "outside.txt")
	r, err := Open(t.Context(), filepath.Join(top.root, "videos", "one"))
	if err != nil {
		t.Fatal(err)
	}
	r.write(t, "assets/clip.bin", "x")
	if err := r.Ignore(t.Context(), []string{"assets"}); err != nil {
		t.Fatal(err)
	}
	if got, want := r.changes(t), (map[string]ChangeKind{".gitignore": Added, "inside.txt": Added}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	r.save(t)
	if got := top.must(t, "ls-tree", "-r", "--name-only", "HEAD"); got != "videos/one/.gitignore\nvideos/one/inside.txt" {
		t.Errorf("saved %q", got)
	}
	if got := top.changes(t); got["outside.txt"] != Added {
		t.Errorf("the other file: %v", got)
	}
}

func TestPush(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	if has, err := r.HasRemote(t.Context()); has || err != nil {
		t.Errorf("no remote: %v %v", has, err)
	}
	remote := t.TempDir()
	r.must(t, "init", "--quiet", "--bare", remote)
	r.must(t, "remote", "add", "backup", remote)
	if err := r.Push(t.Context()); err != nil {
		t.Errorf("no versions yet: %v", err)
	}
	r.write(t, "a.txt", "1")
	r.save(t)
	r.write(t, "a.txt", "2")
	for range 2 { // the second has nothing to send
		if err := r.Push(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.changes(t); got["a.txt"] != Modified {
		t.Errorf("pushing saved a version: %v", got)
	}
	if got, want := r.must(t, "ls-remote", "backup", "main"), r.must(t, "rev-parse", "HEAD"); !strings.HasPrefix(got, want) {
		t.Errorf("remote has %q, want %s", got, want)
	}

	// Another PC pushes first.
	other := newRepo(t)
	other.must(t, "remote", "add", "origin", remote)
	other.must(t, "pull", "--quiet", "origin", "main")
	other.write(t, "b.txt", "1")
	other.save(t)
	if err := other.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.save(t)
	if err := r.Push(t.Context()); !errors.Is(err, ErrBehind) {
		t.Errorf("behind: %v", err)
	}
}

func TestOpenOutsideARepository(t *testing.T) {
	t.Parallel()
	if _, err := Open(t.Context(), t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Errorf("outside a repository: %v", err)
	}
}

func TestSetIdentity(t *testing.T) {
	config := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	r := newRepo(t)
	r.write(t, "a.txt", "a")
	if _, err := r.Save(t.Context(), "note"); !errors.Is(err, ErrNoIdentity) {
		t.Fatalf("without a name: %v", err)
	}
	if name, email, err := Identity(t.Context()); err != nil || name+email != "" {
		t.Errorf("before it is set: %q %q %v", name, email, err)
	}
	if err := SetIdentity(t.Context(), "Ann", " "); err == nil {
		t.Error("accepted no address")
	}
	if err := SetIdentity(t.Context(), "Ann O'Test", "ann@example.com"); err != nil {
		t.Fatal(err)
	}
	if name, email, err := Identity(t.Context()); err != nil || name != "Ann O'Test" || email != "ann@example.com" {
		t.Errorf("identity: %q %q %v", name, email, err)
	}
	r.save(t)
	if got := r.must(t, "log", "-1", "--format=%an <%ae>"); got != "Ann O'Test <ann@example.com>" {
		t.Errorf("got %s", got)
	}
}
