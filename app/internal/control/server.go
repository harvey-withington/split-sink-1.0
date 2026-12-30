package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
)

// Client is a program that said hello.
type Client struct {
	Kind Kind
	Name string
}

// Handler answers what clients ask.
type Handler interface {
	// Welcome accepts a client, or says why not.
	Welcome(Client) (Welcome, error)
	// Call answers one request. ctx ends when the client goes away.
	Call(ctx context.Context, client Client, method string, params json.RawMessage) (any, error)
	// State is what a client that watches is sent.
	State(Client) (any, error)
}

// Server passes requests on to a Handler.
type Server struct {
	handler Handler

	mu       sync.Mutex
	watchers map[chan struct{}]bool
}

// NewServer makes a server.
func NewServer(handler Handler) *Server {
	return &Server{handler: handler, watchers: map[chan struct{}]bool{}}
}

// Serve accepts clients until ctx ends.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	for {
		conn, err := listener.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		go s.serve(ctx, conn)
	}
}

// Changed sends the clients that watch the new state. One that is slow gets
// only the newest.
func (s *Server) Changed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for wake := range s.watchers {
		select {
		case wake <- struct{}{}:
		default: // it hasn't got to the last one yet
		}
	}
}

// connection is one client's.
type connection struct {
	server   *Server
	conn     net.Conn
	client   *Client // nil until it has said hello
	sending  sync.Mutex
	watching bool
}

func (s *Server) serve(ctx context.Context, conn net.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	c := &connection{server: s, conn: conn}
	lines := bufio.NewScanner(conn)
	lines.Buffer(nil, maxMessage)
	for lines.Scan() {
		var m message
		if json.Unmarshal(lines.Bytes(), &m) != nil || m.Method == "" {
			return // it isn't one of ours
		}
		switch {
		case m.Method == methodHello:
			welcome, err := c.hello(m.Params)
			c.answer(m.ID, welcome, err)
			if err != nil {
				return
			}
		case c.client == nil:
			return
		case m.Method == methodWatch:
			c.answer(m.ID, struct{}{}, nil)
			c.watch(ctx)
		default: // it can take long, and another request may come meanwhile
			go func() {
				result, err := s.handler.Call(ctx, *c.client, m.Method, m.Params)
				c.answer(m.ID, result, err)
			}()
		}
	}
}

func (c *connection) hello(params json.RawMessage) (Welcome, error) {
	var h Hello
	if err := json.Unmarshal(params, &h); err != nil {
		return Welcome{}, err
	}
	if c.client != nil {
		return Welcome{}, Refuse(ReasonNotAllowed, "this connection has said hello already")
	}
	if h.Protocol != Protocol {
		return Welcome{}, Refuse(ReasonProtocol, "this program and Split Sink are of different ages; update both")
	}
	client := Client{Kind: h.Kind, Name: h.Name}
	welcome, err := c.server.handler.Welcome(client)
	if err != nil {
		return Welcome{}, err
	}
	welcome.Protocol = Protocol
	c.client = &client
	return welcome, nil
}

// watch sends the state now and whenever it changes.
func (c *connection) watch(ctx context.Context) {
	if c.watching {
		return
	}
	c.watching = true
	wake := make(chan struct{}, 1)
	wake <- struct{}{}
	c.server.mu.Lock()
	c.server.watchers[wake] = true
	c.server.mu.Unlock()
	go func() {
		defer func() {
			c.server.mu.Lock()
			delete(c.server.watchers, wake)
			c.server.mu.Unlock()
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			}
			state, err := c.server.handler.State(*c.client)
			if err != nil {
				return
			}
			if raw, err := json.Marshal(state); err != nil || c.send(message{Method: methodChanged, Params: raw}) != nil {
				return
			}
		}
	}()
}

// answer replies to a request. One without an ID wants no answer.
func (c *connection) answer(id *int64, result any, err error) {
	if id == nil {
		return
	}
	m := message{ID: id}
	if err == nil {
		m.Result, err = json.Marshal(result)
	}
	if err != nil {
		m.Result = nil
		if !errors.As(err, &m.Error) {
			m.Error = Refuse(ReasonFailed, err.Error())
		}
	}
	_ = c.send(m) // a client that is gone also ends serve
}

func (c *connection) send(m message) error {
	m.JSONRPC = version
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.sending.Lock()
	defer c.sending.Unlock()
	_, err = c.conn.Write(append(raw, '\n'))
	return err
}
