package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	blockStart = "# >>> Split Sink (managed, do not edit)"
	blockEnd   = "# <<< Split Sink"
)

// ErrIgnoreBlock means the markers around our part of .gitignore are damaged,
// so the app can't tell its lines from the user's.
var ErrIgnoreBlock = errors.New("the Split Sink section of .gitignore is damaged; delete its lines, including the ones with >>> and <<<, and try again")

// Ignore makes our block in the project's .gitignore list exactly folders,
// and leaves every other line alone.
func (r *Repo) Ignore(ctx context.Context, folders []string) error {
	path := filepath.Join(r.root, ".gitignore")
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// The last matching line wins, so a line below the block, such as
	// "!/assets/", can undo it. The block then moves to the end.
	for _, atEnd := range []bool{false, true} {
		text, err := withBlock(string(raw), folders, atEnd)
		if err != nil {
			return err
		}
		if text != string(raw) {
			if err := replaceFile(path, text); err != nil {
				return err
			}
			raw = []byte(text)
		}
		missed, err := r.notIgnored(ctx, folders)
		if err != nil || len(missed) == 0 {
			return err
		}
		if atEnd {
			return errors.New("git still doesn't ignore " + strings.Join(missed, ", "))
		}
	}
	return nil
}

// notIgnored lists the folders git's ignore rules don't cover.
func (r *Repo) notIgnored(ctx context.Context, folders []string) ([]string, error) {
	if len(folders) == 0 {
		return nil, nil
	}
	// --no-index: the rules alone, whether or not files are tracked.
	out, err := r.gitInput(ctx, strings.Join(folders, "/\x00")+"/\x00", "check-ignore", "--no-index", "--stdin", "-z")
	var failed *Error
	if errors.As(err, &failed) && failed.Code == 1 {
		return folders, nil // none is ignored
	}
	if err != nil {
		return nil, err
	}
	ignored := strings.Split(out, "\x00")
	var missed []string
	for _, folder := range folders {
		if !slices.Contains(ignored, folder+"/") {
			missed = append(missed, folder)
		}
	}
	return missed, nil
}

// Ignored picks out the paths that git leaves out of versions. Folders end in "/".
func (r *Repo) Ignored(ctx context.Context, paths []string) (map[string]bool, error) {
	ignored := map[string]bool{}
	out, err := r.gitInput(ctx, strings.Join(paths, "\x00")+"\x00", "check-ignore", "--stdin", "-z")
	var failed *Error
	if errors.As(err, &failed) && failed.Code == 1 {
		return ignored, nil // none is
	}
	for path := range strings.SplitSeq(out, "\x00") {
		ignored[path] = true
	}
	return ignored, err
}

// withBlock is text with our block listing folders: in place, or moved to the
// end. With no folders there is no block.
func withBlock(text string, folders []string, atEnd bool) (string, error) {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	lines := strings.SplitAfter(text, "\n")
	start, end := -1, -1
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case blockStart:
			if start >= 0 {
				return "", ErrIgnoreBlock
			}
			start = i
		case blockEnd:
			if start < 0 || end >= 0 {
				return "", ErrIgnoreBlock
			}
			end = i
		}
	}
	if (start < 0) != (end < 0) {
		return "", ErrIgnoreBlock
	}

	before, after := text, ""
	if start >= 0 {
		before, after = strings.Join(lines[:start], ""), strings.Join(lines[end+1:], "")
		if atEnd {
			before, after = before+after, ""
		}
	}
	if len(folders) == 0 {
		return before + after, nil
	}
	if before != "" && !strings.HasSuffix(before, "\n") {
		before += eol
	}
	block := []string{blockStart}
	for _, folder := range slices.Sorted(slices.Values(folders)) {
		block = append(block, "/"+escape(folder)+"/")
	}
	return before + strings.Join(append(block, blockEnd), eol) + eol + after, nil
}

// escape makes a folder's name match only itself. "#", "!" and trailing
// spaces are safe already, between the slashes around it.
func escape(folder string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(folder)
}

func replaceFile(path, text string) error {
	if err := os.WriteFile(path+".tmp", []byte(text), 0o644); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return errors.Join(err, os.Remove(path+".tmp"))
	}
	return nil
}
