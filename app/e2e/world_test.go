// Package e2e tries the built app as a user has it: real processes, real servers
// and a network that fails. The app's folder is in SPLITSINK_E2E, and without it
// nothing runs:
//
//	npm run e2e
//
// Everything is thrown away after. The logins of the servers go to this user's
// Credential Manager, under nicknames that start with "e2e-", and are removed.
package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	mathrand "math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/rclone/rclone/cmd/serve/s3"
	_ "github.com/rclone/rclone/cmd/serve/sftp"
	_ "github.com/rclone/rclone/cmd/serve/webdav"
	"github.com/rclone/rclone/fs/rc"

	"github.com/harvey-withington/split-sink-1.0/app/internal/cloud"
	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

const (
	user     = "ann"
	password = "a pass: word"
	key      = "AKIDEXAMPLE"
	secret   = "secretsecretsecret"
	patience = 40 * time.Second
)

// world is a server with a folder of its own, and the PCs that sync with it.
type world struct {
	t       *testing.T
	service string
	account string
	line    *line
	disk    string // what is on the server, as far as the account goes
	online  string // git's online copy
	answers map[string]string
}

func newWorld(t *testing.T, service string) *world {
	t.Helper()
	if os.Getenv("SPLITSINK_E2E") == "" {
		t.Skip("SPLITSINK_E2E isn't set; use npm run e2e")
	}
	random := make([]byte, 4)
	_, _ = rand.Read(random)
	w := &world{t: t, service: service, account: "e2e-" + service + "-" + hex.EncodeToString(random), disk: tempDir(t)}
	w.online = filepath.Join(tempDir(t), "film.git")
	run(t, "", "git", "init", "-q", "--bare", "-b", "main", w.online)

	params := rc.Params{"type": service, "fs": w.disk, "dir_cache_time": "5ms"}
	switch service {
	case "s3":
		params["auth_key"] = []string{key + "," + secret}
		w.disk = filepath.Join(w.disk, "bucket")
		if err := os.Mkdir(w.disk, 0o755); err != nil {
			t.Fatal(err)
		}
	case "sftp":
		params["authorized_keys"] = "" // not those of whoever runs the tests
		fallthrough
	default:
		params["user"], params["pass"] = user, password
	}
	w.line = newLine(t, serve(t, params))
	host, port, _ := net.SplitHostPort(w.line.Addr)
	w.answers = map[string]map[string]string{
		"s3": {
			"provider": "Other", "endpoint": "http://" + w.line.Addr, "folder": "bucket",
			"access_key_id": key, "secret_access_key": secret,
		},
		"sftp":   {"host": host, "port": port, "user": user, "pass": password},
		"webdav": {"url": "http://" + w.line.Addr, "user": user, "pass": password},
	}[service]
	return w
}

func serve(t *testing.T, params rc.Params) (addr string) {
	t.Helper()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr = free.Addr().String()
	_ = free.Close()
	params["addr"] = addr
	out, err := rc.Calls.Get("serve/start").Fn(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = rc.Calls.Get("serve/stop").Fn(context.Background(), rc.Params{"id": out["id"]}) })
	return addr
}

// pc is a PC: the app with settings of its own, and its copy of the project.
type pc struct {
	*world
	data, root string
	app        *exec.Cmd
	conn       *control.Conn
}

// newPC connects the account and starts the app. The first one makes the project
// and the others clone it.
func (w *world) newPC(name string) *pc {
	w.t.Helper()
	dir := tempDir(w.t)
	p := &pc{world: w, data: filepath.Join(dir, "data"), root: filepath.Join(dir, name, "film")}
	if err := os.MkdirAll(p.data, 0o700); err != nil {
		w.t.Fatal(err)
	}
	w.connect(p.data)
	w.t.Cleanup(p.kill)
	run(w.t, "", "git", "clone", "-q", w.online, p.root)
	run(w.t, p.root, "git", "config", "user.name", name)
	run(w.t, p.root, "git", "config", "user.email", name+"@example.com")
	p.start()
	return p
}

// connecting: rclone's configuration is one for the process, so there can be one
// cloud.Cloud at a time.
var connecting sync.Mutex

// connect gives the settings in dir the account.
func (w *world) connect(dir string) {
	w.t.Helper()
	connecting.Lock()
	defer connecting.Unlock()
	accounts, err := cloud.Open(dir, cloud.CredentialManager{Service: instance.Key()})
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() {
		if err := accounts.Remove(w.account); err != nil {
			w.t.Error(err)
		}
	})
	if err := accounts.Connect(w.t.Context(), w.account, w.service, w.answers); err != nil {
		w.t.Fatal(err)
	}
}

func (p *pc) start() {
	p.t.Helper()
	p.app = exec.Command(filepath.Join(os.Getenv("SPLITSINK_E2E"), "SplitSink.exe"), "--tray")
	p.app.Env = append(os.Environ(), instance.DataDirVariable+"="+p.data, "GIT_CEILING_DIRECTORIES="+os.TempDir())
	if err := p.app.Start(); err != nil {
		p.t.Fatal(err)
	}
	p.until("the app answers", func() bool {
		var err error
		p.conn, err = control.Dial(p.t.Context(), instance.ID(p.data), control.Hello{Kind: control.KindEditor, Name: "e2e"})
		return err == nil
	})
}

// kill ends the app at once, as a power cut would.
func (p *pc) kill() {
	if p.app == nil {
		return
	}
	if p.conn != nil {
		_ = p.conn.Close()
	}
	_ = p.app.Process.Kill()
	_ = p.app.Wait()
	p.app, p.conn = nil, nil
}

func (p *pc) ask(method string, params map[string]any, result any) error {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	return p.conn.Call(ctx, method, params, result)
}

func (p *pc) must(method string, params map[string]any) {
	p.t.Helper()
	if err := p.ask(method, params, nil); err != nil {
		p.t.Fatalf("%s: %v", method, err)
	}
}

// makeProject sends footage to the server.
func (p *pc) makeProject() {
	p.t.Helper()
	p.must("add", map[string]any{"folder": p.root})
	p.must("route", map[string]any{"root": p.root, "choice": map[string]any{"path": "footage", "to": "cloud", "account": p.account}})
}

func (p *pc) sync() (syncer.Project, error) {
	var after syncer.Project
	err := p.ask("sync", map[string]any{"root": p.root}, &after)
	return after, err
}

// mustSync has to leave nothing for the user.
func (p *pc) mustSync() {
	p.t.Helper()
	after, err := p.sync()
	if err != nil || after.Status != syncer.Synced {
		p.t.Fatalf("%v %s", err, show(after))
	}
}

func show(p syncer.Project) string {
	raw, _ := json.Marshal(p)
	return string(raw)
}

func (p *pc) file(name string) string { return filepath.Join(p.root, filepath.FromSlash(name)) }

func (p *pc) write(name string, content []byte) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p.file(name)), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(p.file(name), content, 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (w *world) until(what string, isTrue func() bool) {
	w.t.Helper()
	for limit := time.Now().Add(patience); !isTrue(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(limit) {
			w.t.Fatalf("never: %s", what)
		}
	}
}

// remote is where the project's footage is on the server.
func (w *world) remote() string { return filepath.Join(w.disk, "Split Sink", "film", "footage") }

// stuff is content that can't be mistaken for another's.
func stuff(seed uint64, size int) []byte {
	out := make([]byte, size)
	_, _ = mathrand.NewChaCha8([32]byte{byte(seed), byte(seed >> 8)}).Read(out)
	return out
}

// files is everything in dir, by its path from there.
func files(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	found := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		name, _ := filepath.Rel(dir, path)
		found[filepath.ToSlash(name)] = content
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return found
}

func expect(t *testing.T, where, dir string, want map[string][]byte) {
	t.Helper()
	got := files(t, dir)
	for name, content := range want {
		if !bytes.Equal(got[name], content) {
			t.Errorf("%s: %s has %d bytes, not the %d it should have", where, name, len(got[name]), len(content))
		}
	}
	for name := range got {
		if _, expected := want[name]; !expected {
			t.Errorf("%s: %s shouldn't be there", where, name)
		}
	}
}

// tempDir is t.TempDir for an app: its window takes a while to let go of a folder.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "split-sink-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 40 {
			if err = os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Log(err)
	})
	return dir
}

func run(t *testing.T, dir, program string, args ...string) string {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v %s", program, strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
