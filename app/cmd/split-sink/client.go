package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
)

// startPatience is how long the app gets to start.
const startPatience = 30 * time.Second

// These are the parts of the app's answers that are used here. The app's own
// types would bring all of rclone with them.
type (
	state struct {
		Paused   bool      `json:"paused"`
		Accounts []account `json:"accounts"`
		Projects []project `json:"projects"`
	}
	account struct {
		Name    string `json:"name"`
		Service string `json:"service"`
	}
	project struct {
		Root      string     `json:"root"`
		Name      string     `json:"name"`
		Status    string     `json:"status"`
		StartedBy string     `json:"startedBy"`
		LastSync  time.Time  `json:"lastSync"`
		Folders   []folder   `json:"folders"`
		Problems  []problem  `json:"problems"`
		Git       string     `json:"git"`
		Conflicts []conflict `json:"conflicts"`
		TooLarge  []string   `json:"tooLarge"`
	}
	folder struct {
		Path      string     `json:"path"`
		To        string     `json:"to"`
		Account   string     `json:"account"`
		Status    string     `json:"status"`
		Progress  progress   `json:"progress"`
		InUse     []string   `json:"inUse"`
		Conflicts []conflict `json:"conflicts"`
		Emptied   string     `json:"emptied"`
		Problem   *problem   `json:"problem"`
	}
	progress struct {
		Files      int64 `json:"files"`
		TotalFiles int64 `json:"totalFiles"`
	}
	problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	conflict struct {
		Path string `json:"path"`
	}
	changes struct {
		GitMissing bool     `json:"gitMissing"`
		Repo       bool     `json:"repo"`
		Files      []change `json:"files"`
	}
	change struct {
		Path   string `json:"path"`
		Kind   string `json:"kind"`
		Folder bool   `json:"folder"`
	}
	found struct {
		Root      string `json:"root"`
		Listed    bool   `json:"listed"`
		Elsewhere bool   `json:"elsewhere"`
	}
)

// client talks to the app, and starts it if it isn't running.
type client struct {
	hello control.Hello
	conn  *control.Conn
}

func (c *client) connect(ctx context.Context) error {
	if c.conn != nil {
		if c.conn.Call(ctx, "state", nil, nil) == nil {
			return nil
		}
		_ = c.conn.Close() // the app was restarted, or no longer lets us in
		c.conn = nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := instance.DataDir(filepath.Dir(exe))
	if err != nil {
		return err
	}
	id := instance.ID(dir)
	c.conn, err = control.Dial(ctx, id, c.hello)
	if !errors.Is(err, control.ErrNotRunning) {
		return err
	}
	app := filepath.Join(filepath.Dir(exe), instance.Key()+".exe")
	if err := exec.Command(app, "--tray").Start(); err != nil {
		return control.ErrNotRunning
	}
	for limit := time.Now().Add(startPatience); time.Now().Before(limit); time.Sleep(100 * time.Millisecond) {
		if c.conn, err = control.Dial(ctx, id, c.hello); !errors.Is(err, control.ErrNotRunning) {
			return err
		}
	}
	return errors.New("Split Sink didn't start in time")
}

func (c *client) call(ctx context.Context, method string, params, result any) error {
	if err := c.connect(ctx); err != nil {
		return err
	}
	return c.conn.Call(ctx, method, params, result)
}

type params map[string]any

func (c *client) state(ctx context.Context) (state, error) {
	var s state
	return s, c.call(ctx, "state", nil, &s)
}

var (
	errNoProject = errors.New("this folder isn't in a Split Sink project. The user can add it in Split Sink's window")
	errElsewhere = errors.New("the everyday Split Sink app syncs this folder, so this test build can't. Use another copy of the project, such as a new clone")
	errNotListed = errors.New("this project isn't on Split Sink's list on this PC. The user can add it in Split Sink's window")
)

// root finds the listed project that dir is in; "" is the working folder.
func (c *client) root(ctx context.Context, dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	var f found
	if err := c.call(ctx, "find", params{"folder": dir}, &f); err != nil {
		return "", err
	}
	switch {
	case f.Root == "":
		return "", errNoProject
	case f.Elsewhere:
		return "", errElsewhere
	case !f.Listed:
		return "", errNotListed
	}
	return f.Root, nil
}

func (c *client) project(ctx context.Context, dir string) (project, error) {
	root, err := c.root(ctx, dir)
	if err != nil {
		return project{}, err
	}
	s, err := c.state(ctx)
	if err != nil {
		return project{}, err
	}
	for _, p := range s.Projects {
		if p.Root == root {
			return p, nil
		}
	}
	return project{}, errNotListed
}

func (c *client) sync(ctx context.Context, dir, note string) (project, error) {
	root, err := c.root(ctx, dir)
	if err != nil {
		return project{}, err
	}
	var p project
	return p, c.call(ctx, "sync", params{"root": root, "note": note}, &p)
}

func (c *client) changes(ctx context.Context, dir string) (changes, error) {
	root, err := c.root(ctx, dir)
	if err != nil {
		return changes{}, err
	}
	var v changes
	return v, c.call(ctx, "changes", params{"root": root}, &v)
}
