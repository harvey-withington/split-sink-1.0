package e2e

import (
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// line is the network between the app and a server: it can be slow, and cut.
type line struct {
	Addr string

	server string
	// perSecond is how many bytes go through, both ways together. 0 is no limit.
	perSecond atomic.Int64
	passed    atomic.Int64

	mu    sync.Mutex
	conns map[net.Conn]bool
	isCut bool
}

func newLine(t *testing.T, server string) *line {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &line{Addr: listener.Addr().String(), server: server, conns: map[net.Conn]bool{}}
	t.Cleanup(func() {
		_ = listener.Close()
		l.Cut()
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go l.join(conn)
		}
	}()
	return l
}

// Cut ends every connection and lets none in until Mend.
func (l *line) Cut() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.isCut = true
	for conn := range l.conns {
		_ = conn.Close()
	}
}

func (l *line) Mend() {
	l.perSecond.Store(0)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.isCut = false
}

// Slow limits the line and counts from now on.
func (l *line) Slow(perSecond int64) {
	l.perSecond.Store(perSecond)
	l.passed.Store(0)
}

func (l *line) keep(conn net.Conn) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.isCut {
		return false
	}
	l.conns[conn] = true
	return true
}

func (l *line) drop(conn net.Conn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.conns, conn)
	_ = conn.Close()
}

func (l *line) join(client net.Conn) {
	defer l.drop(client)
	if !l.keep(client) {
		return
	}
	server, err := net.Dial("tcp", l.server)
	if err != nil {
		return
	}
	defer l.drop(server)
	if !l.keep(server) {
		return
	}
	var both sync.WaitGroup
	for _, way := range [][2]net.Conn{{client, server}, {server, client}} {
		both.Go(func() {
			l.pass(way[1], way[0])
			_ = way[1].Close()
		})
	}
	both.Wait()
}

func (l *line) pass(to io.Writer, from io.Reader) {
	buffer := make([]byte, 32<<10)
	for {
		n, err := from.Read(buffer)
		if n > 0 {
			if _, err := to.Write(buffer[:n]); err != nil {
				return
			}
			l.passed.Add(int64(n))
			if limit := l.perSecond.Load(); limit > 0 {
				time.Sleep(time.Duration(n) * time.Second / time.Duration(limit))
			}
		}
		if err != nil {
			return
		}
	}
}
