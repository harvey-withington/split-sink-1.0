// Package keep puts a small hidden file in empty folders, as neither git nor a
// sync with Drive has any other way to know them.
package keep

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

const (
	// Name is the file's name, which is a widespread convention.
	Name = ".gitkeep"
	// Text is what is in it. It tells ours from those that others made, which
	// are never touched.
	Text = "Split Sink keeps this empty folder in sync.\n"
)

// Rules say which folders and files to leave out.
type Rules struct {
	// Skip leaves a folder and all in it alone. Paths are from the root, with
	// forward slashes.
	Skip func(folder string) bool
	// Ignored picks out the paths that aren't synced; folders end in "/". It is
	// asked about many at once.
	Ignored func(paths []string) (map[string]bool, error)
}

// Folders gives every empty folder below root a file, and takes ours out of
// those that have something else in them by now. The root itself needs none.
func Folders(root string, rules Rules) error {
	var errs []error
	note := func(err error) { errs = append(errs, err) }
	err := walk(root, rules, visitor{
		empty:      func(folder string) { note(mark(filepath.Join(root, filepath.FromSlash(folder)))) },
		marked:     func(file string, remove bool) { note(tend(file, remove)) },
		unreadable: note,
	})
	return errors.Join(append(errs, err)...)
}

// Empty lists the folders that Folders would give a file, and changes nothing.
// It passes over those that can't be read.
func Empty(root string, rules Rules) ([]string, error) {
	var found []string
	err := walk(root, rules, visitor{
		empty:      func(folder string) { found = append(found, folder) },
		marked:     func(string, bool) {},
		unreadable: func(error) {},
	})
	return found, err
}

// visitor is told what walk finds.
type visitor struct {
	empty func(folder string)
	// marked gets the full path of a file called Name, and whether its folder
	// can do without.
	marked     func(file string, remove bool)
	unreadable func(err error)
}

func walk(root string, rules Rules, visit visitor) error {
	for level := []string{""}; len(level) > 0; {
		var next []string
		for _, folder := range level {
			full := filepath.Join(root, filepath.FromSlash(folder))
			entries, err := os.ReadDir(full)
			if errors.Is(err, os.ErrNotExist) {
				continue // deleted meanwhile
			}
			if err != nil {
				visit.unreadable(err)
				continue
			}
			if folder != "" && slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == ".git" }) {
				continue // a repository of its own
			}
			marked := false
			var paths []string
			for _, entry := range entries {
				switch name := path.Join(folder, entry.Name()); {
				case entry.Name() == ".git":
					// Git's own, in the root.
				case entry.Name() == Name:
					marked = true
				case !entry.IsDir():
					paths = append(paths, name)
				case rules.Skip == nil || !rules.Skip(name):
					paths = append(paths, name+"/")
				}
			}
			if folder != "" && len(entries) == 0 {
				visit.empty(folder)
				continue
			}
			// Only folders matter here, unless there is a file of ours.
			if !marked {
				paths = slices.DeleteFunc(paths, func(p string) bool { return !strings.HasSuffix(p, "/") })
			}
			ignored := map[string]bool{}
			if rules.Ignored != nil && len(paths) > 0 {
				if ignored, err = rules.Ignored(paths); err != nil {
					return err
				}
			}
			paths = slices.DeleteFunc(paths, func(p string) bool { return ignored[p] })
			for _, p := range paths {
				if sub, isFolder := strings.CutSuffix(p, "/"); isFolder {
					next = append(next, sub)
				}
			}
			if marked {
				visit.marked(filepath.Join(full, Name), folder == "" || len(paths) > 0)
			}
		}
		level = next
	}
	return nil
}

func mark(folder string) error {
	file := filepath.Join(folder, Name)
	if err := os.WriteFile(file, []byte(Text), 0o644); err != nil {
		return err
	}
	return hide(file)
}

// tend removes a file of ours that is no longer needed, and hides one that came
// from another PC.
func tend(file string, remove bool) error {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(len(Text)+2) {
		return nil
	}
	raw, err := os.ReadFile(file)
	if err != nil || strings.TrimSpace(string(raw)) != strings.TrimSpace(Text) { // git may change line ends
		return nil
	}
	if remove {
		return os.Remove(file)
	}
	return hide(file)
}

func hide(file string) error {
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	attributes, err := windows.GetFileAttributes(name)
	if err != nil || attributes&windows.FILE_ATTRIBUTE_HIDDEN != 0 {
		return err
	}
	return windows.SetFileAttributes(name, attributes|windows.FILE_ATTRIBUTE_HIDDEN)
}
