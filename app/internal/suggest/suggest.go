// Package suggest looks through a project and says where its folders could go,
// from the kinds of files in them. Its rules are fixed and nothing leaves this
// PC. It never decides: the user accepts a suggestion or not.
package suggest

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/project"
)

// Why is the reason for a suggestion, for the window to put into words.
type Why string

const (
	// TooLarge files are more than GitHub accepts.
	TooLarge Why = "tooLarge"
	// Media is mostly video, audio, images or design files.
	Media Why = "media"
	// MadeAgain can be made again at any time, such as a cache.
	MadeAgain Why = "madeAgain"
	// Program is what another program, such as an AI, gave as its Reason.
	Program Why = "program"
)

// Suggestion is a destination for a folder.
type Suggestion struct {
	// Path is from the project root, with forward slashes.
	Path string              `json:"path"`
	To   project.Destination `json:"to"`
	// Account is for the cloud; "" when there is none yet.
	Account string `json:"account"`
	Why     Why    `json:"why"`
	// What is in the folder, for Media and TooLarge.
	Images int   `json:"images"`
	Videos int   `json:"videos"`
	Sounds int   `json:"sounds"`
	Files  int   `json:"files"`
	Large  int   `json:"large"`
	Bytes  int64 `json:"bytes"`
	// By is the program that suggested it, and Reason is in its words.
	By     string `json:"by"`
	Reason string `json:"reason"`
}

// enoughMedia is what makes media worth keeping out of git. A few icons among
// code are better off in it.
const enoughMedia = 10 << 20

// Rules are what Look needs to know about the project.
type Rules struct {
	// Large is the size over which git's online copy refuses a file.
	Large int64
	// Skip says which of these folders to leave alone, with all that is in them.
	Skip func(folders []string) (map[string]bool, error)
	// Tracked is how many files in a folder are in git already.
	Tracked func(folder string) (int, error)
}

// tally is what is in a folder, with the folders in it.
type tally struct {
	path                                  string
	images, videos, sounds, design, files int
	large                                 int
	bytes, mediaBytes                     int64
	directLarge                           bool // it has a large file of its own, not in a folder inside
	again                                 bool // it can be made again
	children                              []*tally
}

// Look goes through the project at root.
func Look(ctx context.Context, root string, rules Rules) ([]Suggestion, error) {
	top, err := look(ctx, root, rules)
	if err != nil {
		return nil, err
	}
	found := []Suggestion{}
	for _, child := range top.children {
		child.suggest(&found)
	}
	out := found[:0]
	for _, s := range found {
		if s.Why == MadeAgain {
			// Somebody chose to have it in git.
			if n, err := rules.Tracked(s.Path); err != nil {
				return nil, err
			} else if n > 0 {
				continue
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// look counts what is in every folder. It goes down one level at a time, so that
// git has to be asked only once for each.
func look(ctx context.Context, root string, rules Rules) (*tally, error) {
	top := &tally{}
	levels := [][]*tally{{top}}
	for level := levels[0]; len(level) > 0; level = levels[len(levels)-1] {
		inside := map[string]*tally{} // the folder each one is in
		var folders []string
		for _, t := range level {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for _, folder := range t.read(root, rules.Large) {
				inside[folder] = t
				folders = append(folders, folder)
			}
		}
		skip := map[string]bool{}
		if len(folders) > 0 {
			var err error
			if skip, err = rules.Skip(folders); err != nil {
				return nil, err
			}
		}
		next := []*tally{}
		for _, folder := range folders {
			if skip[folder] {
				continue
			}
			child := &tally{path: folder, again: madeAgain[strings.ToLower(path.Base(folder))]}
			inside[folder].children = append(inside[folder].children, child)
			if !child.again {
				next = append(next, child)
			}
		}
		levels = append(levels, next)
	}
	for _, level := range slices.Backward(levels) {
		for _, t := range level {
			for _, child := range t.children {
				t.add(child)
			}
		}
	}
	return top, nil
}

// read counts the files directly in a folder and returns the folders. What
// can't be read has nothing to say.
func (t *tally) read(root string, large int64) (folders []string) {
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(t.path)))
	for _, entry := range entries {
		if !entry.IsDir() {
			t.count(entry, large)
		} else if name := strings.ToLower(entry.Name()); name != ".git" && name != ".split-sink" {
			folders = append(folders, path.Join(t.path, entry.Name()))
		}
	}
	return folders
}

func (t *tally) count(entry fs.DirEntry, large int64) {
	info, err := entry.Info()
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	t.files++
	t.bytes += info.Size()
	if info.Size() > large {
		t.large++
		t.directLarge = true
	}
	switch kinds[strings.ToLower(filepath.Ext(entry.Name()))] {
	case image:
		t.images++
	case video:
		t.videos++
	case sound:
		t.sounds++
	case design:
		t.design++
	default:
		return
	}
	t.mediaBytes += info.Size()
}

func (t *tally) add(child *tally) {
	t.images += child.images
	t.videos += child.videos
	t.sounds += child.sounds
	t.design += child.design
	t.files += child.files
	t.large += child.large
	t.bytes += child.bytes
	t.mediaBytes += child.mediaBytes
}

func (t *tally) media() int { return t.images + t.videos + t.sounds + t.design }

// holdsAgain reports whether something inside should go nowhere. Folders with
// destinations can't be inside each other, so this one can't have its own then.
func (t *tally) holdsAgain() bool {
	return slices.ContainsFunc(t.children, func(c *tally) bool { return c.again || c.holdsAgain() })
}

// suggest finds the highest folders in which everything agrees.
func (t *tally) suggest(found *[]Suggestion) {
	if t.again {
		*found = append(*found, Suggestion{Path: t.path, To: project.Nowhere, Why: MadeAgain})
		return
	}
	mostly := t.media()*2 >= t.files && t.mediaBytes*10 >= t.bytes*9
	if mostly && (t.mediaBytes >= enoughMedia || t.large > 0) && !t.holdsAgain() {
		*found = append(*found, t.suggestion(Media))
		return
	}
	before := len(*found)
	for _, child := range t.children {
		child.suggest(found)
	}
	if t.directLarge && len(*found) == before {
		*found = append(*found, t.suggestion(TooLarge))
	}
}

func (t *tally) suggestion(why Why) Suggestion {
	return Suggestion{
		Path: t.path, To: project.Cloud, Why: why, Images: t.images, Videos: t.videos, Sounds: t.sounds,
		Files: t.files, Large: t.large, Bytes: t.bytes,
	}
}
