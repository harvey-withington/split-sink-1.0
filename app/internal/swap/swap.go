// Package swap reads and replaces small files that something else may have open
// at that very moment: the window while a sync runs, or a virus scanner.
// Windows then refuses, but only for an instant.
package swap

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

const (
	tries = 40
	pause = 25 * time.Millisecond
)

// Read is os.ReadFile, with patience.
func Read(path string) (raw []byte, err error) {
	err = patiently(func() error {
		raw, err = os.ReadFile(path)
		return err
	}, windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION)
	return raw, err
}

// Write puts raw in the file at path. It is written beside the file and swapped
// in, so a crash can't leave half.
func Write(path string, raw []byte, mode os.FileMode) error {
	beside := path + ".tmp"
	busy := []error{windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_ACCESS_DENIED}
	if err := patiently(func() error { return os.WriteFile(beside, raw, mode) }, busy...); err != nil {
		return err
	}
	if err := patiently(func() error { return os.Rename(beside, path) }, busy...); err != nil {
		return errors.Join(err, os.Remove(beside))
	}
	return nil
}

func patiently(try func() error, busy ...error) error {
	for n := 1; ; n++ {
		err := try()
		if err == nil || n == tries || !isAny(err, busy) {
			return err
		}
		time.Sleep(pause)
	}
}

func isAny(err error, targets []error) bool {
	for _, target := range targets {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
