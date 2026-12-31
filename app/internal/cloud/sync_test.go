package cloud

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
	"github.com/harvey-withington/split-sink-1.0/app/internal/keep"
)

func content(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	}
	return string(raw)
}

// lock opens a file as a program that shares it with nobody.
func lock(t *testing.T, path string) (unlock func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	open := true
	unlock = func() {
		if open {
			_ = windows.CloseHandle(h)
			open = false
		}
	}
	t.Cleanup(unlock)
	return unlock
}

// world is a Drive, played by a local folder, and the PCs that sync with it.
type world struct {
	t     *testing.T
	drive string
	old   string // versions that were replaced or deleted in Drive
	runs  int
	// account, remote and place are what the PCs call it.
	account, remote, place string
	// source is what a copy of a file from there is called after.
	source string
	// setsTime is for a service that gives files its own time, and toTheSecond for
	// one that keeps theirs without the fraction.
	setsTime, toTheSecond bool
	stillThere            func() error
	// run syncs with a service; nil is with the folders above.
	run func(ctx context.Context, job Job, run string, report func(Progress)) (Result, error)
}

type pc struct {
	*world
	dir  string
	last Progress
}

func newWorld(t *testing.T) *world {
	dir := t.TempDir()
	return &world{
		t: t, drive: filepath.Join(dir, "drive"), old: filepath.Join(dir, "old"), source: "Drive",
		account: "personal", remote: "drive",
		stillThere: func() error { return nil },
	}
}

func (w *world) pc() *pc { return &pc{world: w, dir: w.t.TempDir()} }

func (p *pc) path(name string) string { return filepath.Join(p.dir, "footage", name) }

func (p *pc) try(ctx context.Context, change func(*Job)) (Result, error) {
	p.runs++
	job := Job{
		Account: p.account, Folder: p.path(""), RemotePath: p.remote, Private: filepath.Join(p.dir, "private"),
		PreviousHere: filepath.Join(p.dir, "old", strconv.Itoa(p.runs)),
	}
	if change != nil {
		change(&job)
	}
	p.last = Progress{}
	run, report := strconv.Itoa(p.runs), func(now Progress) { p.last = now }
	if p.world.run != nil {
		return p.world.run(ctx, job, run, report)
	}
	return syncDir(ctx, job, p.drive, filepath.Join(p.old, run), p.stillThere, report)
}

// sync has to work, and leave nothing for the user.
func (p *pc) sync() {
	p.t.Helper()
	if result, err := p.try(p.t.Context(), nil); err != nil || len(result.Conflicts)+len(result.InUse) > 0 || result.Emptied != "" {
		p.t.Fatalf("%+v %v", result, err)
	}
}

func (p *pc) write(name, text string) {
	p.t.Helper()
	write(p.t, p.path(name), []byte(text))
}

func (p *pc) remove(name string) {
	p.t.Helper()
	if err := os.Remove(p.path(name)); err != nil {
		p.t.Fatal(err)
	}
}

// waitForClock lets time pass for a service that only knows the time to the
// second, and nothing else about a change that keeps a file's size.
func waitForClock(w *world) {
	if w.setsTime || w.toTheSecond {
		time.Sleep(serverTime + 100*time.Millisecond)
	}
}

// files lists what is in a folder: path and content.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		found[filepath.ToSlash(rel)] = content(t, path)
		return err
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return found
}

func expect(t *testing.T, what, dir string, want map[string]string) {
	t.Helper()
	got := files(t, dir)
	for name, text := range want {
		if have, ok := got[name]; !ok || have != text {
			t.Errorf("%s: %s is %.40q (there: %v), want %.40q", what, name, have, ok, text)
		}
		delete(got, name)
	}
	for name := range got {
		t.Errorf("%s: %s shouldn't be there", what, name)
	}
}

func TestDecide(t *testing.T) {
	const y, n = true, false
	for _, test := range []struct {
		c    changes
		want action
	}{
		{changes{n, n, y, n, n, n}, forget},
		{changes{y, n, n, n, n, n}, upload},
		{changes{n, y, n, n, n, n}, download},
		{changes{y, n, y, n, n, n}, deleteHere},
		{changes{n, y, y, n, n, n}, deleteThere},
		{changes{y, n, y, y, n, n}, upload},   // changed here, deleted there
		{changes{n, y, y, n, y, n}, download}, // and the other way round
		{changes{y, y, n, n, n, y}, remember},
		{changes{y, y, n, n, n, n}, ask}, // never the same, as far as is known
		{changes{y, y, y, n, n, n}, nothing},
		{changes{y, y, y, y, n, n}, upload},
		{changes{y, y, y, n, y, n}, download},
		{changes{y, y, y, y, y, n}, ask},
		{changes{y, y, y, y, y, y}, remember}, // the same change on both
	} {
		if got := decide(test.c); got != test.want {
			t.Errorf("%+v: %v, want %v", test.c, got, test.want)
		}
	}
}

func TestTwoPCs(t *testing.T) { everywhere(t, twoPCs) }

func twoPCs(t *testing.T, newWorld func(*testing.T) *world) {
	w := newWorld(t)
	one, two := w.pc(), w.pc()
	big := string(bytes.Repeat([]byte("split sink "), 200_000))
	one.write("raw/clip.bin", big)
	one.write("été/{take} [1].txt", "first")
	one.write("gone.txt", "gone")
	one.write("Thumbs.db", "junk")
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(one.path("raw/clip.bin"), old, old); err != nil {
		t.Fatal(err)
	}
	all := map[string]string{"raw/clip.bin": big, "été/{take} [1].txt": "first", "gone.txt": "gone"}

	one.sync()
	total := int64(len(big) + 9)
	if want := (Progress{Bytes: total, TotalBytes: total, Files: 3, TotalFiles: 3}); one.last != want {
		t.Errorf("first sync: %+v, want %+v", one.last, want)
	}
	expect(t, "Drive", w.drive, all)
	one.sync()
	two.sync()
	if two.last.Files != 3 {
		t.Errorf("a new PC: %+v", two.last)
	}
	expect(t, "a new PC", two.path(""), all)
	if info, err := os.Stat(two.path("raw/clip.bin")); err != nil || !w.setsTime && !info.ModTime().Equal(old) {
		t.Errorf("the file's own time: %v %v", info, err)
	}
	for _, p := range []*pc{one, two} {
		if p.sync(); p.last != (Progress{}) {
			t.Errorf("nothing had changed: %+v", p.last)
		}
	}

	waitForClock(w)
	// What Harvey tried: a change on one PC has to reach the other.
	two.write("été/{take} [1].txt", "second PC")
	two.write("new.txt", "new")
	two.remove("gone.txt")
	two.sync()
	if two.last.Files != 2 || two.last.Bytes != 12 {
		t.Errorf("keeping old versions was counted: %+v", two.last)
	}
	one.sync()
	all = map[string]string{"raw/clip.bin": big, "été/{take} [1].txt": "second PC", "new.txt": "new"}
	expect(t, "Drive", w.drive, all)
	expect(t, "the second PC", two.path(""), all)
	all["Thumbs.db"] = "junk"
	expect(t, "the first PC", one.path(""), all)
	// And nothing is lost.
	expect(t, "kept in Drive", w.old, map[string]string{"6/été/{take} [1].txt": "first", "6/gone.txt": "gone"})
	expect(t, "kept here", filepath.Join(one.dir, "old"), map[string]string{"7/été/{take} [1].txt": "first", "7/gone.txt": "gone"})
	if got := files(t, filepath.Join(one.dir, "private")); got[".gitignore"] != "*\n" || len(got) != 2 {
		t.Errorf("private files: %v", got)
	}
}

func TestDeletedFolderGoesButAChangeSurvives(t *testing.T) {
	everywhere(t, deletedFolderGoesButAChangeSurvives)
}

func deletedFolderGoesButAChangeSurvives(t *testing.T, newWorld func(*testing.T) *world) {
	w := newWorld(t)
	one, two := w.pc(), w.pc()
	one.write("day 1/a.txt", "a")
	one.write("day 1/b.txt", "b")
	one.write("keep.txt", "k")
	one.sync()
	two.sync()
	if err := os.RemoveAll(one.path("day 1")); err != nil {
		t.Fatal(err)
	}
	two.write("day 1/b.txt", "changed")
	one.sync()
	expect(t, "Drive", w.drive, map[string]string{"keep.txt": "k"})
	two.sync()
	want := map[string]string{"keep.txt": "k", "day 1/b.txt": "changed"}
	expect(t, "the second PC", two.path(""), want)
	expect(t, "Drive", w.drive, want)
	two.remove("day 1/b.txt")
	two.sync()
	if _, err := os.Stat(one.path("day 1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("deleted by hand: %v", err)
	}
	one.sync()
	expect(t, "the first PC", one.path(""), map[string]string{"keep.txt": "k"})
}

func TestConflicts(t *testing.T) { everywhere(t, conflicts) }

func conflicts(t *testing.T, newWorld func(*testing.T) *world) {
	for choice, want := range map[conflict.Choice]map[string]string{
		conflict.Here:  {"cut.txt": "two's", "other.txt": "o"},
		conflict.There: {"cut.txt": "one!", "other.txt": "o"},
		conflict.Both:  {"cut.txt": "two's", "cut (from Drive).txt": "one!", "other.txt": "o"},
	} {
		t.Run(string(choice), func(t *testing.T) {
			w := newWorld(t)
			if copied, found := want["cut (from Drive).txt"]; found {
				delete(want, "cut (from Drive).txt")
				want["cut (from "+w.source+").txt"] = copied
			}
			one, two := w.pc(), w.pc()
			one.write("cut.txt", "first")
			one.sync()
			two.sync()
			one.write("cut.txt", "one!")
			two.write("cut.txt", "two's")
			two.write("other.txt", "o")
			one.sync()
			for range 2 { // it stays a question until it is answered
				result, err := two.try(t.Context(), nil)
				if err != nil || len(result.Conflicts) != 1 || result.Conflicts[0].Path != "cut.txt" || result.Conflicts[0].There.Size != 4 {
					t.Fatalf("%+v %v", result, err)
				}
				expect(t, "untouched", two.path(""), map[string]string{"cut.txt": "two's", "other.txt": "o"})
				expect(t, "Drive", w.drive, map[string]string{"cut.txt": "one!", "other.txt": "o"})
			}
			result, err := two.try(t.Context(), func(j *Job) { j.Choices = map[string]conflict.Choice{"cut.txt": choice} })
			if err != nil || len(result.Conflicts) != 0 {
				t.Fatalf("%+v %v", result, err)
			}
			if two.last.Bytes != two.last.TotalBytes || two.last.Files != two.last.TotalFiles {
				t.Errorf("progress: %+v", two.last)
			}
			expect(t, "after choosing", two.path(""), want)
			expect(t, "Drive", w.drive, want)
			two.sync()
			one.sync()
			expect(t, "the first PC", one.path(""), want)
		})
	}
}

// Without a memory of these files, as after an update of the app, what is the
// same is only noted and nothing is taken for deleted.
func TestFirstSyncOfFilesOnBothSides(t *testing.T) { everywhere(t, firstSyncOfFilesOnBothSides) }

func firstSyncOfFilesOnBothSides(t *testing.T, newWorld func(*testing.T) *world) {
	w := newWorld(t)
	one := w.pc()
	one.write("same.txt", "same")
	one.write("differs.txt", "mine")
	one.write("here.txt", "here")
	write(t, filepath.Join(w.drive, "same.txt"), []byte("same"))
	write(t, filepath.Join(w.drive, "differs.txt"), []byte("ours"))
	write(t, filepath.Join(w.drive, "there.txt"), []byte("there"))
	old := time.Now().Add(-time.Hour)
	// Files of the same size and time count as the same, so these can't be written at once.
	for _, name := range []string{"same.txt", "differs.txt"} {
		if err := os.Chtimes(one.path(name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	result, err := one.try(t.Context(), nil)
	if err != nil || len(result.Conflicts) != 1 || one.last.Files != 2 {
		t.Errorf("%+v %v %+v", result, err, one.last)
	}
	expect(t, "here", one.path(""), map[string]string{"same.txt": "same", "differs.txt": "mine", "here.txt": "here", "there.txt": "there"})
	expect(t, "Drive", w.drive, map[string]string{"same.txt": "same", "differs.txt": "ours", "here.txt": "here", "there.txt": "there"})
}

func TestEmptiedFolderIsAQuestion(t *testing.T) { everywhere(t, emptiedFolderIsAQuestion) }

func emptiedFolderIsAQuestion(t *testing.T, newWorld func(*testing.T) *world) {
	setup := func(t *testing.T) (*world, *pc, map[string]string) {
		w := newWorld(t)
		one := w.pc()
		one.write("a.txt", "a")
		one.write("b.txt", "b")
		one.sync()
		return w, one, map[string]string{"a.txt": "a", "b.txt": "b"}
	}
	for name, gone := range map[string]Emptied{"here": EmptiedHere, "there": EmptiedThere} {
		t.Run(name, func(t *testing.T) {
			w, one, all := setup(t)
			dir := one.path("")
			if gone == EmptiedThere {
				dir = w.drive
			}
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			if result, err := one.try(t.Context(), nil); err != nil || result.Emptied != gone {
				t.Fatalf("%+v %v", result, err)
			}
			if result, err := one.try(t.Context(), func(j *Job) { j.Restore = true }); err != nil || result.Emptied != "" {
				t.Fatalf("%+v %v", result, err)
			}
			expect(t, "here", one.path(""), all)
			expect(t, "Drive", w.drive, all)
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			if _, err := one.try(t.Context(), func(j *Job) { j.Delete = true }); err != nil {
				t.Fatal(err)
			}
			expect(t, "deleted here", one.path(""), nil)
			expect(t, "deleted in Drive", w.drive, nil)
		})
	}
}

// The files that keep empty folders come and go like others, but leave no old
// copies, and a folder with nothing else in it has been emptied.
func TestKeptFolders(t *testing.T) { everywhere(t, keptFolders) }

func keptFolders(t *testing.T, newWorld func(*testing.T) *world) {
	w := newWorld(t)
	one, two := w.pc(), w.pc()
	kept := func(p *pc) {
		t.Helper()
		if err := keep.Folders(p.path(""), keep.Rules{}); err != nil {
			t.Fatal(err)
		}
		p.sync()
	}
	one.write("a.txt", "a")
	one.write("b.txt", "b")
	if err := os.MkdirAll(one.path("day 1/raw"), 0o755); err != nil {
		t.Fatal(err)
	}
	kept(one)
	kept(two)
	if content(t, two.path("day 1/raw/"+keep.Name)) != keep.Text {
		t.Error("the empty folder didn't arrive")
	}

	two.write("day 1/raw/clip.mov", "clip")
	kept(two)
	kept(one)
	expect(t, "with a file in it", one.path(""), map[string]string{"a.txt": "a", "b.txt": "b", "day 1/raw/clip.mov": "clip"})
	if _, err := os.Stat(w.old); err == nil {
		t.Error("an old copy of a file that nobody misses")
	}

	// Deleted on one PC, it doesn't come back from the other.
	if err := os.RemoveAll(one.path("day 1")); err != nil {
		t.Fatal(err)
	}
	kept(one)
	kept(two)
	kept(one)
	for _, p := range []*pc{one, two} {
		if _, err := os.Stat(p.path("day 1")); err == nil {
			t.Error("the deleted folder is back")
		}
	}

	if err := os.Mkdir(one.path("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	one.remove("a.txt")
	one.remove("b.txt")
	if err := keep.Folders(one.path(""), keep.Rules{}); err != nil {
		t.Fatal(err)
	}
	if result, err := one.try(t.Context(), nil); err != nil || result.Emptied != EmptiedHere {
		t.Errorf("emptied without a question: %+v %v", result, err)
	}
}

func TestFilesInUseWaitForNextTime(t *testing.T) {
	w := newWorld(t)
	one, two := w.pc(), w.pc()
	for _, name := range []string{"up.txt", "down.txt", "delete.txt", "free.txt"} {
		one.write(name, "one")
	}
	one.sync()
	two.sync()
	one.write("down.txt", "longer")
	one.remove("delete.txt")
	one.sync()
	two.write("up.txt", "longer")
	two.write("free.txt", "longer")
	var unlock []func()
	for _, name := range []string{"up.txt", "down.txt", "delete.txt"} {
		unlock = append(unlock, lock(t, two.path(name)))
	}
	result, err := two.try(t.Context(), nil)
	if err != nil || !slices.Equal(result.InUse, []string{"delete.txt", "down.txt", "up.txt"}) {
		t.Errorf("%+v %v", result, err)
	}
	expect(t, "Drive", w.drive, map[string]string{"up.txt": "one", "down.txt": "longer", "free.txt": "longer"})
	for _, free := range unlock {
		free()
	}
	two.sync()
	want := map[string]string{"up.txt": "longer", "down.txt": "longer", "free.txt": "longer"}
	expect(t, "Drive", w.drive, want)
	expect(t, "here", two.path(""), want)
}

func TestOnlyTheTimeChanged(t *testing.T) { everywhere(t, onlyTheTimeChanged) }

func onlyTheTimeChanged(t *testing.T, newWorld func(*testing.T) *world) {
	w := newWorld(t)
	one := w.pc()
	one.write("a.txt", "a")
	one.sync()
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(one.path("a.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	if one.sync(); one.last != (Progress{}) {
		t.Errorf("uploaded again: %+v", one.last)
	}
	m, err := loadMemory(memoryFile(filepath.Join(one.dir, "private"), one.account, one.remote), one.place)
	if err != nil || !m["a.txt"].Here.Equal(later.Truncate(100)) {
		t.Errorf("the new time wasn't noted: %+v %v", m, err)
	}
}

func TestNothingAnywhereAndCancel(t *testing.T) { everywhere(t, nothingAnywhereAndCancel) }

func nothingAnywhereAndCancel(t *testing.T, newWorld func(*testing.T) *world) {
	w := newWorld(t)
	one := w.pc()
	if _, err := one.try(t.Context(), nil); !errors.Is(err, ErrNotInDrive) {
		t.Errorf("no folder on either side: %v", err)
	}
	if _, err := os.Stat(one.path("")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a folder was made for nothing")
	}
	one.write("a.txt", "a")
	ctx, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()
	if _, err := one.try(ctx, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("cancelled: %v", err)
	}
	one.sync()
	one.remove("a.txt")
	one.write("b.txt", "b")
	one.sync()
	expect(t, "Drive", w.drive, map[string]string{"b.txt": "b"})
}

func TestExists(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "file.txt"), nil)
	for path, want := range map[string]bool{dir: true, filepath.Join(dir, "file.txt"): true, filepath.Join(dir, "no"): false, filepath.Join(dir, "no", "deeper"): false} {
		if got, err := exists(t.Context(), path); err != nil || got != want {
			t.Errorf("%s: %v %v", path, got, err)
		}
	}
}
