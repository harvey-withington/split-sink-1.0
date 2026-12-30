// Command split-sink is Split Sink for scripts and AI tools. It asks the running
// app, which does the work, and starts it if need be.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
)

// version is set by scripts/release.ps1.
var version = "dev"

const usage = `Split Sink for scripts and AI tools. The Split Sink app does the work.

  split-sink status [folder]           how all projects are doing, or one
  split-sink changes [folder]          what the next sync saves in git
  split-sink sync [-m note] [folder]   sync a project and wait
  split-sink open [folder]             show the project in the window
  split-sink mcp                       serve AI tools over MCP
  split-sink version

The folder can be any in the project, and is the working folder if left out.
sync exits with 1 if it failed, and with 3 if the user has to choose something.
`

// Exit codes.
const (
	exitFailed = 1
	exitUsage  = 2
	exitAsking = 3
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, errs io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errs, usage)
		return exitUsage
	}
	c := &client{hello: control.Hello{Kind: control.KindCommandLine, Name: "the command line"}}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(errs)
	flags.Usage = func() { fmt.Fprint(errs, usage) }
	note := ""
	if args[0] == "sync" {
		flags.StringVar(&note, "m", "", "what changed")
	}
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() > 1 {
		if err == nil {
			flags.Usage()
		}
		return exitUsage
	}
	folder := flags.Arg(0)

	var err error
	switch args[0] {
	case "status":
		if folder == "" {
			var s state
			if s, err = c.state(ctx); err == nil {
				fmt.Fprint(out, overview(s))
			}
			break
		}
		var p project
		if p, err = c.project(ctx, folder); err == nil {
			fmt.Fprint(out, describe(p))
		}
	case "changes":
		var v changes
		if v, err = c.changes(ctx, folder); err == nil {
			fmt.Fprint(out, v)
		}
	case "sync":
		var p project
		if p, err = c.sync(ctx, folder, note); err == nil {
			fmt.Fprint(out, describe(p))
			switch p.Status {
			case "failed":
				return exitFailed
			case "asking":
				return exitAsking
			}
		}
	case "open":
		root := ""
		if root, err = c.root(ctx, folder); err == nil {
			err = c.call(ctx, "show", params{"root": root}, nil)
		}
	case "mcp":
		err = newServer(version).Run(ctx, &mcp.StdioTransport{})
	case "version", "--version":
		fmt.Fprintln(out, version)
	case "help", "--help", "-h":
		fmt.Fprint(out, usage)
	default:
		flags.Usage()
		return exitUsage
	}
	if err == nil {
		return 0
	}
	if errors.Is(err, control.ErrNotRunning) {
		err = control.ErrNotRunning // without what Windows said
	}
	fmt.Fprintln(errs, err)
	return exitFailed
}
