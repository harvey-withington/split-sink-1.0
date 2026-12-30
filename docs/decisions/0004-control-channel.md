# 0004. One control channel for other programs

Status: accepted
Date: 2026-12-30

## Context

An MCP server, a command line and a VS Code extension all need to ask the
running app something and hear back. Until now, other programs could only start
the app with arguments, which goes one way. Syncing in more than one program would
mean two of them working on the same project at once, and more places that hold
logins.

## Decision

- **The app does all the work.** Others ask it, and start it if it isn't running.
- **A named pipe,** `split-sink-<id>-control`, where the id comes from the folder
  with the app's settings. Only the same Windows user can open it, and only from
  this PC. A web page can't reach a pipe, as it could a port.
- **JSON-RPC 2.0, one message a line.** The first is `hello`, with the protocol's
  number, the kind of program and its name. `watch` sends the state now and after
  every change. `methods` in `app/app_control.go` is the list of the others.
- **The kind decides what is allowed.** An AI or the command line can read, sync,
  suggest and show the window. An editor also passes on what the user decides
  there. An AI gets nothing until the user switches it on in Settings, which is
  asked again at every request.
- **`split-sink.exe`** is the command line and the MCP server. It is a program of
  its own because a window program has no console, and it holds no rclone, so it
  starts at once.
- A sync says who started it.

## Consequences

- The kind is the program's own word. A program that runs as the user could claim to
  be an editor, but it could also change the user's files itself. The limits keep a
  well-meant AI from deciding for the user; they don't stop malware.
- An AI that can run commands can use the command line even with AI access off. That
  allows no more than reading, syncing and suggesting.
- A change that older programs would misunderstand has to raise `Protocol`.
