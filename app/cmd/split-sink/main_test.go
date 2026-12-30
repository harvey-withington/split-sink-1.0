package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
	"github.com/harvey-withington/split-sink-1.0/app/internal/instance"
)

// fakeApp stands in for the app on its pipe.
type fakeApp struct {
	root string

	mu     sync.Mutex
	client control.Client
	asked  []string
}

const testProject = `{"root":%q,"name":"Film","status":"asking","lastSync":"0001-01-01T00:00:00Z","git":"online",
"folders":[{"path":"assets","to":"cloud","account":"work","status":"asking","conflicts":[{"path":"a.mov"}]}]}`

func (f *fakeApp) project() json.RawMessage {
	root, _ := json.Marshal(f.root)
	return json.RawMessage(strings.Replace(testProject, "%q", string(root), 1))
}

func (f *fakeApp) Welcome(c control.Client) (control.Welcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.client = c
	return control.Welcome{Title: "Split Sink"}, nil
}

func (f *fakeApp) State(control.Client) (any, error) { return nil, nil }

func (f *fakeApp) Call(_ context.Context, _ control.Client, method string, params json.RawMessage) (any, error) {
	f.mu.Lock()
	f.asked = append(f.asked, method+" "+string(params))
	f.mu.Unlock()
	switch method {
	case "state":
		return map[string]any{"accounts": []account{{Name: "work", Service: "S3"}}, "projects": []json.RawMessage{f.project()}}, nil
	case "find":
		var in struct{ Folder string }
		_ = json.Unmarshal(params, &in)
		if !strings.HasPrefix(in.Folder, f.root) {
			return found{}, nil
		}
		return found{Root: f.root, Listed: true}, nil
	case "sync":
		return f.project(), nil
	case "changes":
		return json.RawMessage(`{"repo":true,"files":[{"path":"script.md","kind":"modified"}]}`), nil
	}
	return struct{}{}, nil
}

func startFake(t *testing.T) *fakeApp {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(instance.DataDirVariable, dir)
	listener, err := control.Listen(instance.ID(dir))
	if err != nil {
		t.Fatal(err)
	}
	app := &fakeApp{root: filepath.Join(dir, "film")}
	if err := os.MkdirAll(app.root, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { _ = control.NewServer(app).Serve(ctx, listener); close(ended) }()
	t.Cleanup(func() { cancel(); <-ended })
	return app
}

func TestCommands(t *testing.T) {
	app := startFake(t)
	inside := filepath.Join(app.root, "assets")
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"status"}, 0, "[needs the user]"},
		{[]string{"status", inside}, 0, "assets -> account work"},
		{[]string{"changes", inside}, 0, "modified: script.md"},
		{[]string{"sync", "-m", "New cut", inside}, exitAsking, "The user has to choose: changed here and in the account: a.mov"},
		{[]string{"status", filepath.Dir(app.root)}, exitFailed, "isn't in a Split Sink project"},
		{[]string{"open", app.root}, 0, ""},
		{[]string{"nonsense"}, exitUsage, "split-sink status"},
		{[]string{"sync", "one", "two"}, exitUsage, "split-sink status"},
		{nil, exitUsage, "split-sink status"},
	} {
		var out strings.Builder
		if code := run(t.Context(), tc.args, &out, &out); code != tc.code || !strings.Contains(out.String(), tc.want) {
			t.Errorf("%v: %d\n%s", tc.args, code, out.String())
		}
	}
	if app.client.Kind != control.KindCommandLine {
		t.Errorf("%+v", app.client)
	}
}

func TestMCP(t *testing.T) {
	app := startFake(t)
	here, there := mcp.NewInMemoryTransports()
	server, err := newServer("1").Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ai, err := mcp.NewClient(&mcp.Implementation{Name: "claude-code", Title: "Claude Code"}, nil).Connect(t.Context(), there, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ai.Close()

	tools, err := ai.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 6 {
		t.Fatalf("%v %v", tools, err)
	}
	call := func(name string, args map[string]any) (string, bool) {
		t.Helper()
		got, err := ai.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(name, err)
		}
		return got.Content[0].(*mcp.TextContent).Text, got.IsError
	}
	if got, failed := call("list_projects", nil); failed || !strings.Contains(got, "Accounts: work (S3)") {
		t.Error(got)
	}
	if got, failed := call("sync", map[string]any{"folder": app.root, "note": "New cut"}); failed || !strings.Contains(got, "offer show_project") {
		t.Error(got)
	}
	if got, failed := call("project_status", map[string]any{"folder": filepath.Dir(app.root)}); !failed || !strings.Contains(got, "isn't in a Split Sink project") {
		t.Error(got)
	}
	if got, failed := call("suggest_destination", map[string]any{"folder": app.root, "path": "x", "to": "nowhere", "reason": "made again"}); failed {
		t.Error(got)
	}
	app.mu.Lock()
	defer app.mu.Unlock()
	if app.client != (control.Client{Kind: control.KindAI, Name: "Claude Code"}) {
		t.Errorf("%+v", app.client)
	}
	if all := strings.Join(app.asked, "\n"); !strings.Contains(all, `"note":"New cut"`) || !strings.Contains(all, `"reason":"made again"`) {
		t.Error(all)
	}
}
