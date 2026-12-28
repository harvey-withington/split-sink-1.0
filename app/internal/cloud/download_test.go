package cloud

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func setTime(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

// Local folders stand in for Drive.
func TestDownloadOnlyAdds(t *testing.T) {
	drive, here := t.TempDir(), filepath.Join(t.TempDir(), "not", "there", "yet")
	big := bytes.Repeat([]byte("split sink "), 200_000)
	write(t, filepath.Join(drive, "raw", "clip.bin"), big)
	write(t, filepath.Join(drive, "été", "note.txt"), []byte("hello"))
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	setTime(t, filepath.Join(drive, "raw", "clip.bin"), old)

	fetch := func() (Progress, []string) {
		t.Helper()
		var last Progress
		differs, err := fetchDir(t.Context(), drive, here, func(p Progress) { last = p })
		if err != nil {
			t.Fatal(err)
		}
		return last, differs
	}
	total := int64(len(big) + 5)
	if last, differs := fetch(); last != (Progress{Bytes: total, TotalBytes: total, Files: 2, TotalFiles: 2}) || len(differs) != 0 {
		t.Errorf("a new PC: %+v %q", last, differs)
	}
	info, err := os.Stat(filepath.Join(here, "raw", "clip.bin"))
	if err != nil || !info.ModTime().Equal(old) || info.Size() != int64(len(big)) {
		t.Errorf("downloaded: %v %v", info, err)
	}
	// What was just downloaded isn't uploaded again.
	if _, last := upload(t, here, drive, t.TempDir()); last != (Progress{}) {
		t.Errorf("sent back: %+v", last)
	}

	// Changed here, changed there, only here, gone here, and only a new time.
	write(t, filepath.Join(here, "été", "note.txt"), []byte("mine"))
	write(t, filepath.Join(drive, "size.txt"), []byte("one"))
	write(t, filepath.Join(here, "size.txt"), []byte("two"))
	setTime(t, filepath.Join(here, "size.txt"), old)
	write(t, filepath.Join(here, "only here.txt"), []byte("mine"))
	write(t, filepath.Join(drive, "touched.txt"), []byte("same"))
	write(t, filepath.Join(here, "touched.txt"), []byte("same"))
	setTime(t, filepath.Join(here, "touched.txt"), old)
	if err := os.Remove(filepath.Join(here, "raw", "clip.bin")); err != nil {
		t.Fatal(err)
	}
	last, differs := fetch()
	if last.Files != 1 || !slices.Equal(differs, []string{"size.txt", "été/note.txt"}) {
		t.Errorf("again: %+v %q", last, differs)
	}
	for name, want := range map[string]string{"été/note.txt": "mine", "size.txt": "two", "only here.txt": "mine", "raw/clip.bin": string(big)} {
		if got := content(t, filepath.Join(here, name)); got != want {
			t.Errorf("%s was changed", name)
		}
	}
}

func TestDownloadOfNothing(t *testing.T) {
	here := filepath.Join(t.TempDir(), "assets")
	if _, err := fetchDir(t.Context(), filepath.Join(t.TempDir(), "gone"), here, func(Progress) {}); !errors.Is(err, ErrNotInDrive) {
		t.Errorf("not in Drive: %v", err)
	}
	if _, err := os.Stat(here); !errors.Is(err, os.ErrNotExist) {
		t.Error("a folder was made for nothing")
	}
	if _, err := fetchDir(t.Context(), t.TempDir(), here, func(Progress) {}); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(here); err != nil {
		t.Errorf("a folder that is empty in Drive: %v", err)
	}
}

// Another PC uploaded a newer version than the one here.
func TestOlderFilesDontReplaceNewerOnes(t *testing.T) {
	here, drive, previous := t.TempDir(), t.TempDir(), t.TempDir()
	old := time.Now().Add(-time.Hour)
	for _, name := range []string{"cut.txt", "same.txt"} {
		write(t, filepath.Join(here, name), []byte("first"))
		setTime(t, filepath.Join(here, name), old)
	}
	write(t, filepath.Join(drive, "cut.txt"), []byte("other"))
	write(t, filepath.Join(drive, "same.txt"), []byte("first"))
	write(t, filepath.Join(here, "clip.bin.0123abcd"+partialSuffix), []byte("half"))

	left, err := copyDir(t.Context(), here, drive, previous, false, func(Progress) {})
	if err != nil || !slices.Equal(left.Newer, []string{"cut.txt"}) || len(left.InUse) != 0 {
		t.Errorf("left %+v, %v", left, err)
	}
	if got := content(t, filepath.Join(drive, "cut.txt")); got != "other" {
		t.Errorf("the newer version was replaced by %q", got)
	}
	if entries, _ := os.ReadDir(drive); len(entries) != 2 {
		t.Errorf("half a download was uploaded: %v", entries)
	}

	left, err = copyDir(t.Context(), here, drive, previous, true, func(Progress) {})
	if err != nil || len(left.Newer) != 0 {
		t.Errorf("when asked to: %+v, %v", left, err)
	}
	if got := content(t, filepath.Join(drive, "cut.txt")); got != "first" {
		t.Errorf("not replaced: %q", got)
	}
	if got := content(t, filepath.Join(previous, "cut.txt")); got != "other" {
		t.Errorf("the newer version wasn't kept: %q", got)
	}
}
