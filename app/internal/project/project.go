// Package project reads and writes .split-sink/project.json, which says where
// each folder of a project goes. It knows nothing of the UI, git or the cloud.
package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

const (
	folderName = ".split-sink"
	fileName   = "project.json"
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
	raw, err := os.ReadFile(file(root))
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

// Save writes the project file, keeping keys the app doesn't know.
func (p *Project) Save() error {
	if p.ReadOnly {
		return ErrReadOnly
	}
	if err := checkRoutes(p.Routes); err != nil {
		return err
	}
	routes := make([]object, 0, len(p.Routes))
	for _, r := range p.Routes {
		o, err := r.object()
		if err != nil {
			return err
		}
		routes = append(routes, o)
	}
	out := p.raw.clone()
	err := errors.Join(out.set("version", version), out.set("id", p.ID), out.set("name", p.Name), out.set("routes", routes))
	if err != nil {
		return err
	}
	compact, err := encode(out)
	if err != nil {
		return err
	}
	var text bytes.Buffer
	if err := json.Indent(&text, compact, "", "  "); err != nil {
		return err
	}
	text.WriteByte('\n')

	path := file(p.Root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Written beside the file and swapped in, so a crash can't leave half.
	if err := os.WriteFile(path+".tmp", text.Bytes(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return errors.Join(err, os.Remove(path+".tmp"))
	}
	p.raw = out
	return nil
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
// cloud route's Drive folder. taken reports whether another project already
// uses a Drive folder; if so, this one gets a new name there. It reports
// whether anything changed, and doesn't save.
func (p *Project) Complete(taken func(account, remotePath string) bool) bool {
	changed := false
	if p.ID == "" {
		p.ID, changed = uuid.NewString(), true
	}
	if p.Name == "" {
		p.Name, changed = filepath.Base(p.Root), true
	}
	for n := 1; ; n++ {
		folder := remoteFolder(p.Name, n)
		free := true
		for _, r := range p.Routes {
			if r.To == Cloud && r.RemotePath == "" {
				remote := folder + "/" + r.Path
				free = free && validRemote(remote) && !p.usesRemote(r.Account, remote) && !taken(r.Account, remote)
			}
		}
		if !free {
			continue
		}
		for i := range p.Routes {
			if r := &p.Routes[i]; r.To == Cloud && r.RemotePath == "" {
				r.RemotePath, changed = folder+"/"+r.Path, true
			}
		}
		return changed
	}
}

func (p *Project) usesRemote(account, remotePath string) bool {
	for _, r := range p.Routes {
		if r.To == Cloud && r.Account == account && r.RemotePath != "" && overlaps(r.RemotePath, remotePath) {
			return true
		}
	}
	return false
}

// remoteFolder is the nth choice of Drive folder for a project.
func remoteFolder(name string, n int) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == '/' || r == '\\' {
			return '-'
		}
		return r
	}, name)
	if n > 1 || name == "." || name == ".." {
		name = fmt.Sprintf("%s (%d)", name, n)
	}
	return RemoteRoot + "/" + name
}
