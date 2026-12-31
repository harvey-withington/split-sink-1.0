package e2e

import (
	"bytes"
	"testing"
	"time"

	"github.com/harvey-withington/split-sink-1.0/app/internal/syncer"
)

const (
	big  = 12 << 20
	slow = 6 << 20 // a second
)

var services = []string{"sftp", "webdav", "s3"}

// halfway starts a sync on a slow line and returns once much of the big file has
// gone through.
func halfway(p *pc) (ended chan struct{}) {
	p.t.Helper()
	p.line.Slow(slow)
	ended = make(chan struct{})
	conn := p.conn
	go func() {
		defer close(ended)
		_ = conn.Call(p.t.Context(), "sync", map[string]any{"root": p.root}, nil)
	}()
	p.until("half of it went through", func() bool { return p.line.passed.Load() > big/2 })
	return ended
}

func everywhere(t *testing.T, test func(t *testing.T, w *world)) {
	for _, service := range services {
		t.Run(service, func(t *testing.T) {
			t.Parallel()
			test(t, newWorld(t, service))
		})
	}
}

// What another PC gets after an upload that was never finished is either a whole
// file or none.
func whole(t *testing.T, where, dir string, allowed map[string][][]byte) {
	t.Helper()
	for name, content := range files(t, dir) {
		ok := false
		for _, one := range allowed[name] {
			ok = ok || bytes.Equal(content, one)
		}
		if !ok {
			t.Errorf("%s: %s (%d bytes) is a piece of a file", where, name, len(content))
		}
	}
}

func TestKilledDuringAnUpload(t *testing.T) {
	everywhere(t, func(t *testing.T, w *world) {
		one := w.newPC("one")
		one.makeProject()
		first := map[string][]byte{"small.txt": []byte("small"), "big.mov": stuff(1, big)}
		one.write("footage/small.txt", first["small.txt"])
		one.mustSync()
		one.write("footage/big.mov", first["big.mov"])
		halfway(one)
		one.kill()
		w.line.Mend()
		expect(t, "one", one.file("footage"), first)

		// Another PC comes first.
		two := w.newPC("two")
		two.must("add", map[string]any{"folder": two.root})
		two.mustSync()
		whole(t, "two", two.file("footage"), map[string][][]byte{"small.txt": {first["small.txt"]}, "big.mov": {first["big.mov"]}})

		one.start()
		one.mustSync()
		two.mustSync()
		expect(t, "one", one.file("footage"), first)
		expect(t, "two", two.file("footage"), first)
	})
}

func TestKilledWhileReplacing(t *testing.T) {
	everywhere(t, func(t *testing.T, w *world) {
		one, two := w.newPC("one"), (*pc)(nil)
		one.makeProject()
		before, after := stuff(1, big), stuff(2, big+1)
		one.write("footage/big.mov", before)
		one.mustSync()
		two = w.newPC("two")
		two.must("add", map[string]any{"folder": two.root})
		two.mustSync()
		one.write("footage/big.mov", after)
		halfway(one)
		one.kill()
		w.line.Mend()
		two.mustSync()
		whole(t, "two", two.file("footage"), map[string][][]byte{"big.mov": {before, after}})

		one.start()
		one.mustSync()
		two.mustSync()
		for _, p := range []*pc{one, two} {
			expect(t, "after", p.file("footage"), map[string][]byte{"big.mov": after})
		}
		kept := false
		for _, content := range files(t, w.disk) {
			kept = kept || bytes.Equal(content, before)
		}
		if !kept {
			t.Error("the version that was replaced is nowhere on the server")
		}
	})
}

func TestKilledDuringADownload(t *testing.T) {
	everywhere(t, func(t *testing.T, w *world) {
		one := w.newPC("one")
		one.makeProject()
		all := map[string][]byte{"small.txt": []byte("small"), "big.mov": stuff(1, big)}
		for name, content := range all {
			one.write("footage/"+name, content)
		}
		one.mustSync()
		two := w.newPC("two")
		two.must("add", map[string]any{"folder": two.root})
		halfway(two)
		two.kill()
		w.line.Mend()
		whole(t, "two", two.file("footage"), map[string][][]byte{"small.txt": {all["small.txt"]}, "big.mov": {all["big.mov"]}})
		two.start()
		two.mustSync()
		one.mustSync()
		expect(t, "one", one.file("footage"), all)
		expect(t, "two", two.file("footage"), all)
	})
}

func TestTheNetworkGoes(t *testing.T) {
	everywhere(t, func(t *testing.T, w *world) {
		one := w.newPC("one")
		one.makeProject()
		all := map[string][]byte{"a.txt": []byte("a"), "big.mov": stuff(1, big)}
		one.write("footage/a.txt", all["a.txt"])
		one.mustSync()
		one.write("footage/big.mov", all["big.mov"])
		ended := halfway(one)
		w.line.Cut()
		cut := time.Now()
		select {
		case <-ended:
			t.Log("gave up after", time.Since(cut).Round(time.Second))
		case <-time.After(2 * time.Minute):
			t.Fatal("the sync never gave up")
		}
		var state struct{ Projects []syncer.Project }
		if err := one.ask("state", nil, &state); err != nil || len(state.Projects) != 1 || state.Projects[0].Status == syncer.Synced {
			t.Errorf("a sync without a network says it worked: %v %+v", err, state)
		}
		expect(t, "one", one.file("footage"), all)
		w.line.Mend()
		one.mustSync()
		expect(t, "one", one.file("footage"), all)
		whole(t, "the server", w.remote(), map[string][][]byte{"a.txt": {all["a.txt"]}, "big.mov": {all["big.mov"]}})
	})
}
