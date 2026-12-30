// Package project reads and writes .split-sink/project.json, which says where
// each folder of a project goes. It knows nothing of the UI, git or the cloud.
package project

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/harvey-withington/split-sink-1.0/app/internal/swap"
)

const (
	folderName = ".split-sink"
	fileName   = "project.json"
	// stamp names a folder of old versions.
	stamp = "2006-01-02 15.04.05"
	// version is the newest file format the app understands.
	version = 1
)

var (
	// ErrNotProject means there is no project file in a folder or above it.
	ErrNotProject = errors.New("this folder isn't in a Split Sink project")
	// ErrReadOnly means the project file was written by a newer app.
	ErrReadOnly = errors.New("this project was set up by a newer version of Split Sink; update the app to change it")
)

// Project is a project folder and its settings.
type Project struct {
	// Root is the project folder.
	Root string
	// ID and Name may be missing in a template. Complete fills them in.
	ID     string
	Name   string
	Routes []Route
	// ReadOnly is set when a newer app wrote the file. Its routes may mean
	// something this app doesn't know, so it must not be synced either.
	ReadOnly bool

	raw object // the file as it was read, with keys the app doesn't know
}

// New is a project at root with no routes. Nothing is written until Save.
func New(root string) *Project {
	return &Project{Root: root, ID: uuid.NewString(), Name: filepath.Base(root)}
}

func file(root string) string { return filepath.Join(root, folderName, fileName) }

// FindRoot is the nearest folder with a project file, from dir upwards.
func FindRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		info, err := os.Stat(file(dir))
		if err == nil && info.Mode().IsRegular() {
			return dir, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNotProject
		}
		dir = parent
	}
}

// Load reads the project at root.
func Load(root string) (*Project, error) {
	raw, err := swap.Read(file(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotProject
	}
	if err != nil {
		return nil, err
	}
	p, err := parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file(root), err)
	}
	p.Root = root
	return p, nil
}

func parse(raw []byte) (*Project, error) {
	p := &Project{}
	raw = bytes.TrimPrefix(raw, []byte("\ufeff")) // Notepad may add one
	if err := json.Unmarshal(raw, &p.raw); err != nil {
		return nil, err
	}
	var found int
	if err := p.raw.get("version", &found); err != nil {
		return nil, err
	}
	if found < 1 {
		return nil, errors.New(`"version" is missing`)
	}
	p.ReadOnly = found > version

	err := errors.Join(p.raw.get("id", &p.ID), p.raw.get("name", &p.Name), p.readRoutes())
	if p.ReadOnly {
		return p, nil // whatever could be read is shown
	}
	return p, err
}

func (p *Project) readRoutes() error {
	var raw []object
	if err := p.raw.get("routes", &raw); err != nil {
		return err
	}
	routes := make([]Route, 0, len(raw))
	for _, o := range raw {
		r, err := readRoute(o)
		if err != nil {
			return err
		}
		routes = append(routes, r)
	}
	if err := checkRoutes(routes); err != nil {
		return err
	}
	p.Routes = routes
	return nil
}

// Text is what Save writes, with the keys the app doesn't know.
func (p *Project) Text() (string, error) {
	_, text, err := p.encoded()
	return string(text), err
}

func (p *Project) encoded() (object, []byte, error) {
	if p.ReadOnly {
		return object{}, nil, ErrReadOnly
	}
	if err := checkRoutes(p.Routes); err != nil {
		return object{}, nil, err
	}
	routes := make([]object, 0, len(p.Routes))
	for _, r := range p.Routes {
		o, err := r.object()
		if err != nil {
			return object{}, nil, err
		}
		routes = append(routes, o)
	}
	out := p.raw.clone()
	err := errors.Join(out.set("version", version), out.set("id", p.ID), out.set("name", p.Name), out.set("routes", routes))
	if err != nil {
		return object{}, nil, err
	}
	compact, err := encode(out)
	if err != nil {
		return object{}, nil, err
	}
	var text bytes.Buffer
	if err := json.Indent(&text, compact, "", "  "); err != nil {
		return object{}, nil, err
	}
	text.WriteByte('\n')
	return out, text.Bytes(), nil
}

// Save writes the project file.
func (p *Project) Save() error {
	out, text, err := p.encoded()
	if err != nil {
		return err
	}
	if err := write(p.Root, text); err != nil {
		return err
	}
	p.raw = out
	return nil
}

// Restore puts back the project file at root from the Text it had. It never
// replaces one, or makes the project's folder.
func Restore(root, text string) error {
	if _, err := parse([]byte(text)); err != nil {
		return err
	}
	if _, err := os.Stat(root); err != nil {
		return err
	}
	if _, err := os.Stat(file(root)); !errors.Is(err, os.ErrNotExist) {
		return cmp.Or(err, os.ErrExist)
	}
	return write(root, []byte(text))
}

func write(root string, text []byte) error {
	path := file(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return swap.Write(path, text, 0o644)
}

// Rel is the route path for a folder inside the project.
func (p *Project) Rel(folder string) (string, error) {
	rel, err := filepath.Rel(p.Root, folder)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	return rel, checkPath(rel)
}

// Complete fills in what a template may leave out: the id, the name, and each
// cloud route's Drive folder. taken reports whether a Drive folder is already
// there; if so, this project gets a new name for its own. That goes for folders
// named in a template too, or every project made from it would share them. A
// route that skip, if set, picks out is left without one. It reports whether
// anything changed, and doesn't save.
func (p *Project) Complete(taken func(account, remotePath string) (bool, error), skip func(Route) bool) (bool, error) {
	name, routes := p.Name, slices.Clone(p.Routes)
	if name == "" {
		name = filepath.Base(p.Root)
	}
	if p.ID == "" {
		for i, r := range routes {
			if r.RemotePath == "" {
				continue
			}
			used, err := taken(r.Account, r.RemotePath)
			if err != nil {
				return false, err
			}
			if used {
				routes[i].RemotePath = ""
			}
		}
	}
	routes, err := chooseRemotes(name, routes, taken, skip)
	if err != nil {
		return false, err
	}
	changed := p.ID == "" || p.Name == "" || !slices.EqualFunc(p.Routes, routes, func(a, b Route) bool { return a.RemotePath == b.RemotePath })
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.Name, p.Routes = name, routes
	return changed, nil
}

// chooseRemotes gives the cloud routes without a Drive folder one each, all in
// the same project folder.
func chooseRemotes(name string, routes []Route, taken func(account, remotePath string) (bool, error), skip func(Route) bool) ([]Route, error) {
next:
	for n := 1; ; n++ {
		chosen := slices.Clone(routes)
		for i, r := range routes {
			if r.To != Cloud || r.RemotePath != "" || skip != nil && skip(r) {
				continue
			}
			remote := RemoteRoot + "/" + remoteName(name, n) + "/" + r.Path
			if !validRemote(remote) || usesRemote(routes, r.Account, remote) {
				continue next
			}
			used, err := taken(r.Account, remote)
			if err != nil {
				return nil, err
			}
			if used {
				continue next
			}
			chosen[i].RemotePath = remote
		}
		return chosen, nil
	}
}

// Adopt takes what Complete chose for an earlier reading of this project.
// Routes changed since then keep their blanks.
func (p *Project) Adopt(completed *Project) {
	if p.ID == "" {
		p.ID = completed.ID
	}
	if p.Name == "" {
		p.Name = completed.Name
	}
	p.Routes = slices.Clone(p.Routes)
	for i := range p.Routes {
		r := &p.Routes[i]
		for _, c := range completed.Routes {
			if c.Path == r.Path && c.To == r.To && c.Account == r.Account {
				r.RemotePath = c.RemotePath
			}
		}
	}
}

// Separate makes a copied project folder a project of its own, with its own
// Drive folders once Complete has chosen them.
func (p *Project) Separate() {
	p.ID = uuid.NewString()
	p.Routes = slices.Clone(p.Routes)
	for i := range p.Routes {
		p.Routes[i].RemotePath = ""
	}
}

// Previous is the Drive folder for old versions of r's files, replaced at when.
func (p *Project) Previous(r Route, when time.Time) string {
	return strings.Join([]string{RemoteRoot, PreviousFolder, remoteName(p.Name, 1), when.Format(stamp), r.Path}, "/")
}

// PreviousHere is the same on this PC.
func (p *Project) PreviousHere(r Route, when time.Time) string {
	return filepath.Join(p.Private(), "previous", when.Format(stamp), filepath.FromSlash(r.Path))
}

// Private is the folder for what the app keeps about the project on this PC
// only. Whoever makes it also keeps it out of git.
func (p *Project) Private() string { return filepath.Join(p.Root, folderName, "local") }

func usesRemote(routes []Route, account, remotePath string) bool {
	return slices.ContainsFunc(routes, func(r Route) bool {
		return r.To == Cloud && r.Account == account && r.RemotePath != "" && Overlaps(r.RemotePath, remotePath)
	})
}

// remoteName is the nth choice of Drive folder name for a project.
func remoteName(name string, n int) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == '/' || r == '\\' {
			return '-'
		}
		return r
	}, name)
	if n > 1 || name == "" || name == "." || name == ".." {
		name = fmt.Sprintf("%s (%d)", name, n)
	}
	return name
}
