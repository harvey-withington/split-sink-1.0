// Package control lets other programs of the same Windows user ask the running
// app for something and hear back: the command line, the MCP server and the VS
// Code extension. It is JSON-RPC 2.0 over a named pipe, one message a line.
//
// The package only carries messages. What can be asked is up to the app.
package control

import "encoding/json"

// Protocol is raised when an older client or app would no longer understand
// the other.
const Protocol = 1

// Kind is what sort of program a client is. It decides what it may ask.
type Kind string

const (
	KindAI          Kind = "ai"
	KindCommandLine Kind = "commandLine"
	KindEditor      Kind = "editor"
)

// Hello is the first thing a client says.
type Hello struct {
	Protocol int  `json:"protocol"`
	Kind     Kind `json:"kind"`
	// Name is shown to the user, such as "Claude Code".
	Name string `json:"name"`
}

// Welcome is the answer to Hello.
type Welcome struct {
	Protocol int    `json:"protocol"`
	Title    string `json:"title"`
	Version  string `json:"version"`
}

// Reason is why a request was refused, for a client to act on.
type Reason string

const (
	ReasonAIOff      Reason = "aiOff"      // AI access isn't switched on in Settings
	ReasonProtocol   Reason = "protocol"   // the client and the app are too far apart in age
	ReasonNotAllowed Reason = "notAllowed" // not for this kind of client
	ReasonFailed     Reason = "failed"     // the message says why
)

// Error is a refusal or a failure, as clients see it.
type Error struct {
	Code    int       `json:"code"`
	Message string    `json:"message"`
	Data    ErrorData `json:"data"`
}

// ErrorData is the part of an Error that is ours.
type ErrorData struct {
	Reason Reason `json:"reason"`
}

func (e *Error) Error() string { return e.Message }

// Refuse makes an Error.
func Refuse(reason Reason, message string) *Error {
	return &Error{Code: -32000, Message: message, Data: ErrorData{Reason: reason}}
}

const (
	version       = "2.0"
	methodHello   = "hello"
	methodWatch   = "watch"
	methodChanged = "changed" // the app tells a client that watches
	// maxMessage is more than any project's list of changes needs.
	maxMessage = 64 << 20
)

// message is any of the four kinds of JSON-RPC message.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}
