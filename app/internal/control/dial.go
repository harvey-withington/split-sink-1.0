package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
)

// ErrNotRunning means there is no app to talk to.
var ErrNotRunning = errors.New("Split Sink isn't running")

// errGone means the app quit before it answered.
var errGone = errors.New("Split Sink quit before it answered")

// Conn is a client's connection to the app.
type Conn struct {
	// Welcome is what the app said of itself.
	Welcome Welcome

	conn net.Conn

	mu      sync.Mutex
	last    int64
	waiting map[int64]chan message
	gone    bool
}

// Dial connects to the app with this instance ID and says hello.
func Dial(ctx context.Context, id string, hello Hello) (*Conn, error) {
	conn, err := dial(ctx, id)
	if err != nil {
		return nil, errors.Join(ErrNotRunning, err)
	}
	c := &Conn{conn: conn, waiting: map[int64]chan message{}}
	go c.read()
	hello.Protocol = Protocol
	if err := c.Call(ctx, methodHello, hello, &c.Welcome); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// Close ends the connection.
func (c *Conn) Close() error { return c.conn.Close() }

// Call asks something and waits for the answer. result may be nil.
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	answers := make(chan message, 1)
	c.mu.Lock()
	if c.gone {
		c.mu.Unlock()
		return errGone
	}
	c.last++
	id := c.last
	c.waiting[id] = answers
	line, err := json.Marshal(message{JSONRPC: version, ID: &id, Method: method, Params: raw})
	if err == nil {
		_, err = c.conn.Write(append(line, '\n'))
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiting, id)
		c.mu.Unlock()
	}()
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case m, ok := <-answers:
		switch {
		case !ok:
			return errGone
		case m.Error != nil:
			return m.Error
		case result == nil:
			return nil
		}
		return json.Unmarshal(m.Result, result)
	}
}

func (c *Conn) read() {
	lines := bufio.NewScanner(c.conn)
	lines.Buffer(nil, maxMessage)
	for lines.Scan() {
		var m message
		if json.Unmarshal(lines.Bytes(), &m) != nil || m.ID == nil {
			continue
		}
		c.mu.Lock()
		if answers := c.waiting[*m.ID]; answers != nil {
			answers <- m
			delete(c.waiting, *m.ID)
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gone = true
	for id, answers := range c.waiting {
		close(answers)
		delete(c.waiting, id)
	}
}
