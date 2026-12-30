package project

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/split-sink-1.0/app/internal/nickname"
)

// Destination is where a routed folder goes. Folders without a route go to
// git, so git isn't one of them.
type Destination string

const (
	// Cloud copies the folder to an account's Drive.
	Cloud Destination = "cloud"
	// Nowhere keeps the folder on this PC only.
	Nowhere Destination = "nowhere"
)

const (
	// RemoteRoot is the Drive folder that holds every project.
	RemoteRoot = "Split Sink"
	// PreviousFolder, in RemoteRoot, holds the old versions of changed files.
	PreviousFolder = "_previous"
)

// Route sends one folder somewhere other than git.
type Route struct {
	// Path is relative to the project root, with forward slashes.
	Path string
	To   Destination
	// Account is the nickname of a Cloud route's account.
	Account string
	// RemotePath is a Cloud route's folder in Drive. Complete fills it in.
	RemotePath string

	raw object // the route as it was read, with keys the app doesn't know
}

func readRoute(raw object) (Route, error) {
	r := Route{raw: raw}
	err := errors.Join(
		raw.get("path", &r.Path),
		raw.get("to", &r.To),
		raw.get("account", &r.Account),
		raw.get("remotePath", &r.RemotePath),
	)
	r.Path = strings.TrimRight(r.Path, "/")
	return r, err
}

func (r Route) object() (object, error) {
	out := r.raw.clone()
	err := errors.Join(
		out.set("path", r.Path),
		out.set("to", string(r.To)),
		out.set("account", r.Account),
		out.set("remotePath", r.RemotePath),
	)
	return out, err
}

func (r Route) check() error {
	if err := checkPath(r.Path); err != nil {
		return err
	}
	switch r.To {
	case Nowhere:
		return nil
	case Cloud:
		if !nickname.Valid(r.Account) {
			return fmt.Errorf("%s: %q isn't an account nickname (lowercase letters, numbers and hyphens)", r.Path, r.Account)
		}
		if r.RemotePath != "" && !validRemote(r.RemotePath) {
			return fmt.Errorf("%s: %q can't be used as a Drive folder", r.Path, r.RemotePath)
		}
		return nil
	}
	return fmt.Errorf("%s: unknown destination %q", r.Path, r.To)
}

// checkPath refuses anything but a folder inside the project. A project file
// can come from somebody else's repo, so this is what stops one from
// uploading, say, "../../Documents".
func checkPath(p string) error {
	if p == "" || p == "." {
		return errors.New("the project folder itself can't be routed")
	}
	if strings.ContainsAny(p, "\\\r\n\x00") || path.Clean(p) != p || !filepath.IsLocal(filepath.FromSlash(p)) {
		return fmt.Errorf("%q isn't a folder inside the project", p)
	}
	for _, own := range []string{".git", folderName} {
		if Overlaps(p, own) {
			return fmt.Errorf("%s can't be routed", own)
		}
	}
	return nil
}

func validRemote(p string) bool {
	return !strings.ContainsAny(p, "\\\r\n\x00") && path.Clean(p) == p && !path.IsAbs(p) &&
		p != "." && p != ".." && !strings.HasPrefix(p, "../") &&
		!Overlaps(p, RemoteRoot+"/"+PreviousFolder)
}

// Overlaps reports whether a and b are the same folder or one is inside the
// other. Windows and git for Windows ignore case, so this does too.
func Overlaps(a, b string) bool {
	a, b = strings.ToLower(a)+"/", strings.ToLower(b)+"/"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func checkRoutes(routes []Route) error {
	for i, r := range routes {
		if err := r.check(); err != nil {
			return err
		}
		for _, other := range routes[:i] {
			if Overlaps(r.Path, other.Path) {
				return fmt.Errorf("%s and %s overlap, so they can't have separate destinations", other.Path, r.Path)
			}
			if r.RemotePath != "" && other.RemotePath != "" && r.Account == other.Account && Overlaps(r.RemotePath, other.RemotePath) {
				return fmt.Errorf("%s and %s would be mixed together in Drive", other.Path, r.Path)
			}
		}
	}
	return nil
}

// SetRoute sends the folder at path to a destination. account is for Cloud.
// Nothing changes if the result wouldn't be valid.
func (p *Project) SetRoute(folder string, to Destination, account string) error {
	routes := slices.Clone(p.Routes)
	i := slices.IndexFunc(routes, func(r Route) bool { return strings.EqualFold(r.Path, folder) })
	if i < 0 {
		i = len(routes)
		routes = append(routes, Route{Path: folder})
	}
	r := &routes[i]
	if r.To != to || r.Account != account {
		r.RemotePath = "" // it belonged to the old account
	}
	r.To, r.Account = to, account
	if err := checkRoutes(routes); err != nil {
		return err
	}
	p.Routes = routes
	return nil
}

// MoveRoute follows a routed folder that was renamed or moved. It keeps its
// Drive folder, so nothing is uploaded again.
func (p *Project) MoveRoute(from, to string) error {
	routes := slices.Clone(p.Routes)
	i := slices.IndexFunc(routes, func(r Route) bool { return strings.EqualFold(r.Path, from) })
	if i < 0 {
		return fmt.Errorf("%s has no destination of its own", from)
	}
	routes[i].Path = to
	if err := checkRoutes(routes); err != nil {
		return err
	}
	p.Routes = routes
	return nil
}

// RemoveRoute sends the folder at path back to git.
func (p *Project) RemoveRoute(folder string) {
	p.Routes = slices.DeleteFunc(slices.Clone(p.Routes), func(r Route) bool { return strings.EqualFold(r.Path, folder) })
}

// OutsideGit lists the folders git must ignore, sorted.
func (p *Project) OutsideGit() []string {
	out := make([]string, 0, len(p.Routes))
	for _, r := range p.Routes {
		out = append(out, r.Path)
	}
	slices.Sort(out)
	return out
}
