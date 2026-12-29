// Package conflict has what Drive and git have in common when a file changed
// in two places: the file, what the user can choose, and a name for a copy.
package conflict

import (
	"fmt"
	"path"
	"strings"
	"time"
)

// Choice is what to do about a file that changed in two places.
type Choice string

const (
	Here  Choice = "here"  // keep this PC's version
	There Choice = "there" // take the other one
	Both  Choice = "both"  // keep this PC's, and the other one under a new name
)

// Version is one side of a conflict. It is zero if that isn't known.
type Version struct {
	Time time.Time `json:"time"`
	Size int64     `json:"size"`
}

// File changed in two places since they were last the same.
type File struct {
	Path  string  `json:"path"` // from the folder or project it is in, with forward slashes
	Here  Version `json:"here"`
	There Version `json:"there"`
}

// CopyName is a name beside file that isn't taken: "cut (from Drive).txt".
func CopyName(file, source string, taken func(string) bool) string {
	ext := path.Ext(file)
	base := strings.TrimSuffix(file, ext)
	name := fmt.Sprintf("%s (from %s)%s", base, source, ext)
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("%s (from %s %d)%s", base, source, n, ext)
	}
	return name
}
