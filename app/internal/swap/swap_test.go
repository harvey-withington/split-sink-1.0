package swap

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadWhileWriting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	content := bytes.Repeat([]byte("x"), 1000)
	if err := Write(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 500 {
			if raw, err := Read(path); err != nil || !bytes.Equal(raw, content) {
				t.Errorf("read %d bytes: %v", len(raw), err)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	for writing := true; writing; {
		if err := Write(path, content, 0o644); err != nil {
			t.Errorf("write: %v", err)
			<-done
			return
		}
		select {
		case <-done:
			writing = false
		default:
		}
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("left behind: %v", err)
	}
}

func TestWriteWaitsForAReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := Write(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { reader.Close() })
	if err := Write(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if raw, err := Read(path); err != nil || string(raw) != "new" {
		t.Errorf("%q %v", raw, err)
	}
	if _, err := Read(path + "x"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file that isn't there: %v", err)
	}
}
