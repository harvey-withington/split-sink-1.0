package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeApp struct{ version atomic.Int64 }

func (f *fakeApp) Welcome(c Client) (Welcome, error) {
	if c.Kind == KindAI {
		return Welcome{}, Refuse(ReasonAIOff, "off")
	}
	return Welcome{Title: "Test"}, nil
}

func (f *fakeApp) Call(ctx context.Context, c Client, method string, params json.RawMessage) (any, error) {
	switch method {
	case "echo":
		return map[string]string{"name": c.Name, "text": string(params)}, nil
	case "wait":
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return nil, errors.New("no such thing")
}

func (f *fakeApp) State(Client) (any, error) { return f.version.Load(), nil }

func start(t *testing.T) (string, *Server, *fakeApp) {
	t.Helper()
	id := "split-sink-test-" + uuid.NewString()
	listener, err := Listen(id)
	if err != nil {
		t.Fatal(err)
	}
	app := &fakeApp{}
	server := NewServer(app)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return id, server, app
}

func TestCalls(t *testing.T) {
	id, _, _ := start(t)
	c, err := Dial(t.Context(), id, Hello{Kind: KindEditor, Name: "Été"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Welcome.Title != "Test" {
		t.Errorf("%+v", c.Welcome)
	}
	// A long one doesn't hold up the others.
	ctx, cancel := context.WithCancel(t.Context())
	waited := make(chan error, 1)
	go func() { waited <- c.Call(ctx, "wait", nil, nil) }()
	var got map[string]string
	if err := c.Call(t.Context(), "echo", "日本\n"+strings.Repeat("x", 1<<20), &got); err != nil {
		t.Fatal(err)
	}
	if got["name"] != "Été" || !strings.HasPrefix(got["text"], `"日本\n`) || len(got["text"]) < 1<<20 {
		t.Errorf("%.60v", got)
	}
	var refusal *Error
	if err := c.Call(t.Context(), "other", nil, nil); !errors.As(err, &refusal) || refusal.Data.Reason != ReasonFailed {
		t.Errorf("%v", err)
	}
	cancel()
	if err := <-waited; !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func TestRefusals(t *testing.T) {
	id, _, _ := start(t)
	var refusal *Error
	if _, err := Dial(t.Context(), id, Hello{Kind: KindAI}); !errors.As(err, &refusal) || refusal.Data.Reason != ReasonAIOff {
		t.Errorf("%v", err)
	}
	if _, err := Dial(t.Context(), "split-sink-none", Hello{}); !errors.Is(err, ErrNotRunning) {
		t.Errorf("%v", err)
	}
	if _, err := Listen(id); err == nil {
		t.Error("a second app could take over the pipe")
	}
	// Nothing is answered before hello.
	conn, err := dial(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"echo"}` + "\n"))
	if n, err := conn.Read(make([]byte, 1)); err == nil {
		t.Errorf("%d bytes", n)
	}
}

func TestWatch(t *testing.T) {
	id, server, app := start(t)
	conn, err := dial(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write([]byte(`{"id":1,"method":"hello","params":{"protocol":1,"kind":"editor"}}` + "\n" + `{"id":2,"method":"watch"}` + "\n"))
	lines := bufio.NewScanner(conn)
	next := func() string {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if !lines.Scan() {
			t.Fatal(lines.Err())
		}
		return lines.Text()
	}
	next()
	next()
	if got := next(); !strings.Contains(got, `"changed","params":0`) {
		t.Error(got)
	}
	for range 100 { // more than it reads
		app.version.Add(1)
		server.Changed()
	}
	for !strings.Contains(next(), `"params":100}`) {
	}
}
