package cloud

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// upload copies src to a local folder, standing in for Drive.
func upload(t *testing.T, src, dst, previous string) ([]string, Progress) {
	t.Helper()
	var last Progress
	left, err := copyDir(t.Context(), src, dst, previous, false, func(p Progress) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if len(left.Newer) > 0 {
		t.Errorf("thought to be newer there: %q", left.Newer)
	}
	return left.InUse, last
}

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

func TestCopyReportsProgressAndRepeatsNothing(t *testing.T) {
	src, dst, previous := t.TempDir(), t.TempDir(), t.TempDir()
	big := bytes.Repeat([]byte("split sink "), 200_000)
	write(t, filepath.Join(src, "raw", "clip.bin"), big)
	write(t, filepath.Join(src, "été", "note.txt"), []byte("hello"))
	total := int64(len(big) + 5)

	_, last := upload(t, src, dst, previous)
	if want := (Progress{Bytes: total, TotalBytes: total, Files: 2, TotalFiles: 2}); last != want {
		t.Errorf("first copy: %+v, want %+v", last, want)
	}
	if content(t, filepath.Join(dst, "raw", "clip.bin")) != string(big) {
		t.Error("copied file differs")
	}

	// Copy only: a file deleted here stays there.
	if err := os.Remove(filepath.Join(src, "été", "note.txt")); err != nil {
		t.Fatal(err)
	}
	if _, last := upload(t, src, dst, previous); last != (Progress{}) {
		t.Errorf("second copy transferred something: %+v", last)
	}
	content(t, filepath.Join(dst, "été", "note.txt"))
}

func TestChangedFileKeepsItsOldVersion(t *testing.T) {
	src, dst, previous := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "not", "there", "yet")
	write(t, filepath.Join(src, "raw", "a.txt"), []byte("one"))
	upload(t, src, dst, previous)
	if _, err := os.Stat(previous); !errors.Is(err, os.ErrNotExist) {
		t.Error("a folder for old versions was made with none to keep")
	}
	write(t, filepath.Join(src, "raw", "a.txt"), []byte("three"))
	_, last := upload(t, src, dst, previous)
	if got := content(t, filepath.Join(dst, "raw", "a.txt")); got != "three" {
		t.Errorf("new version: %q", got)
	}
	if got := content(t, filepath.Join(previous, "raw", "a.txt")); got != "one" {
		t.Errorf("old version: %q", got)
	}
	if last.Files != 1 || last.Bytes != 5 {
		t.Errorf("keeping the old version was counted as an upload: %+v", last)
	}
}

func TestFilesInUseWaitForNextTime(t *testing.T) {
	src, dst, previous := t.TempDir(), t.TempDir(), t.TempDir()
	const odd = "raw/{take} [1].txt"
	write(t, filepath.Join(src, odd), []byte("one"))
	write(t, filepath.Join(src, "raw", "take 1.txt"), []byte("one"))
	upload(t, src, dst, previous)

	write(t, filepath.Join(src, odd), []byte("two, longer"))
	write(t, filepath.Join(src, "raw", "take 1.txt"), []byte("two, longer"))
	unlock := lock(t, filepath.Join(src, odd))
	inUse, _ := upload(t, src, dst, previous)
	if !reflect.DeepEqual(inUse, []string{odd}) {
		t.Errorf("in use: %q", inUse)
	}
	if got := content(t, filepath.Join(dst, odd)); got != "one" {
		t.Errorf("the cloud copy of a file in use changed: %q", got)
	}
	if got := content(t, filepath.Join(dst, "raw", "take 1.txt")); got != "two, longer" {
		t.Errorf("the other file wasn't uploaded: %q", got)
	}

	unlock()
	if inUse, _ := upload(t, src, dst, previous); len(inUse) != 0 {
		t.Errorf("still in use: %q", inUse)
	}
	if got := content(t, filepath.Join(dst, odd)); got != "two, longer" {
		t.Errorf("not picked up next time: %q", got)
	}
}

// A file can be locked after the check for that.
func TestFileLockedDuringUpload(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "a.txt"), []byte("a"))
	write(t, filepath.Join(src, "b.txt"), []byte("b"))
	lock(t, filepath.Join(src, "a.txt"))
	left, err := copyFiles(t.Context(), src, dst, t.TempDir(), false, func(Progress) {})
	if err != nil || !slices.Equal(left.InUse, []string{"a.txt"}) {
		t.Errorf("got %q %v", left.InUse, err)
	}
	if got := content(t, filepath.Join(dst, "b.txt")); got != "b" {
		t.Errorf("the other file: %q", got)
	}
}

func TestMissingFolderAndCancel(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	if _, err := copyDir(t.Context(), filepath.Join(src, "gone"), dst, t.TempDir(), false, func(Progress) {}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing folder: %v", err)
	}
	write(t, filepath.Join(src, "a.txt"), []byte("a"))
	ctx, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()
	if _, err := copyDir(ctx, src, dst, t.TempDir(), false, func(Progress) {}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("cancelled: %v", err)
	}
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
