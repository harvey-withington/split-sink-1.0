package cloud

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/swap"
)

// memory is what a folder's files were like when this PC and Drive last had
// the same ones. Comparing both sides with it tells a file that was changed or
// deleted on one side from one that is new on the other.
//
// It is kept with the project's files, out of git, because it is about these
// very files: it goes where they go, and a new clone starts without.
type memory map[string]remembered // by keyOf the path

type remembered struct {
	Path  string    `json:"path"`
	Size  int64     `json:"size"`
	Here  time.Time `json:"here"` // when it was last changed, by each side's account
	There time.Time `json:"there"`
	// Sum is a checksum of the content; "" if it isn't known. Hash is its kind,
	// and "" is MD5, which was the only one at first.
	Sum  string `json:"md5"`
	Hash string `json:"hash,omitempty"`
}

type memoryDoc struct {
	Version int `json:"version"`
	// Place is the ID of the place it is about, if that has one. An account of the
	// same name can be connected to another place later.
	Place string       `json:"place,omitempty"`
	Files []remembered `json:"files"`
}

const memoryVersion = 1

// memoryFile is different for each Drive folder, so that a folder sent
// elsewhere, or a project made separate, starts anew.
func memoryFile(dir, account, remotePath string) string {
	sum := sha256.Sum256([]byte(account + "\n" + remotePath))
	return filepath.Join(dir, hex.EncodeToString(sum[:8])+".json")
}

func loadMemory(path, place string) (memory, error) {
	raw, err := swap.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return memory{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc memoryDoc
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Version != memoryVersion || doc.Place != place {
		// Without it nothing is deleted, and what differs becomes a question.
		return memory{}, nil
	}
	m := memory{}
	for _, file := range doc.Files {
		m[keyOf(file.Path)] = file
	}
	return m, nil
}

func (m memory) save(path, place string) error {
	doc := memoryDoc{Version: memoryVersion, Place: place, Files: make([]remembered, 0, len(m))}
	for _, file := range m {
		doc.Files = append(doc.Files, file)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err := makePrivate(filepath.Dir(path)); err != nil {
		return err
	}
	if err := swap.Write(path, raw, 0o644); err != nil {
		return fmt.Errorf("couldn't remember what was synced: %w", err)
	}
	return nil
}

// makePrivate makes a folder that git leaves out, itself included.
func makePrivate(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ignore := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(ignore); err == nil {
		return nil
	}
	return os.WriteFile(ignore, []byte("*\n"), 0o644)
}

// HasSynced reports whether these files have been synced with a Drive folder
// before, from this copy of the project.
func HasSynced(private, account, remotePath string) bool {
	raw, err := swap.Read(memoryFile(private, account, remotePath))
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	var doc memoryDoc
	return err != nil || json.Unmarshal(raw, &doc) == nil && len(doc.Files) > 0
}

// Forget makes the next sync with a Drive folder start anew: nothing counts as
// deleted, on either side.
func Forget(private, account, remotePath string) error {
	err := os.Remove(memoryFile(private, account, remotePath))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
