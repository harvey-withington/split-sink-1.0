package main

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/harvey-withington/split-sink-1.0/app/internal/control"
)

// syncPatience is less than the minute after which some AI tools give up.
const syncPatience = 50 * time.Second

const instructions = `Split Sink keeps project folders in sync: most files through git, and big or media folders through cloud storage. Each folder of a project has one destination.

- Before work on a project, project_status says whether it is up to date. sync also brings in what other PCs changed.
- After finishing a piece of work, sync with a note that says what was done, unless the user commits by hand. Sync commits everything in the project that changed, and pushes it.
- Put big or media files in a folder that goes to the cloud, not in one that goes to git.
- Decisions belong to the user: conflicts, deleted folders, destinations and accounts. When a sync needs one, tell the user what the question is and offer show_project, which opens Split Sink's window at that project. Don't try to work around it by editing .split-sink or moving files.`

type inFolder struct {
	Folder string `json:"folder,omitempty" jsonschema:"Full path of any folder in the project. Leave out for the working folder."`
}

type syncInput struct {
	inFolder
	Note string `json:"note,omitempty" jsonschema:"What was changed, in one short line, as for a commit message."`
}

type suggestInput struct {
	inFolder
	Path    string `json:"path" jsonschema:"The folder to suggest a destination for, from the project folder, with forward slashes."`
	To      string `json:"to" jsonschema:"cloud, git or nowhere. Nowhere means no backup, so only for files that can be made again."`
	Account string `json:"account,omitempty" jsonschema:"The nickname of the cloud account, from list_projects. Only for cloud."`
	Reason  string `json:"reason" jsonschema:"Why, in one short sentence for the user."`
}

// bridge has one connection to the app for all calls.
type bridge struct {
	mu     sync.Mutex
	client client
}

func (b *bridge) use(req *mcp.CallToolRequest) *client {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client.hello.Name == "" {
		b.client.hello = control.Hello{Kind: control.KindAI, Name: "AI"}
		if init := req.Session.InitializeParams(); init != nil && init.ClientInfo != nil {
			b.client.hello.Name = cmp.Or(init.ClientInfo.Title, init.ClientInfo.Name, "AI")
		}
	}
	return &b.client
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// add adds a tool that answers in words.
func add[In any](server *mcp.Server, b *bridge, tool *mcp.Tool, do func(context.Context, *client, In) (string, error)) {
	mcp.AddTool(server, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		answer, err := do(ctx, b.use(req), in)
		if err != nil {
			return nil, nil, err
		}
		return text(answer), nil, nil
	})
}

func newServer(version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "split-sink", Title: "Split Sink", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	b := &bridge{}
	no := false
	reads := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}

	add(server, b, &mcp.Tool{Name: "list_projects", Description: "All Split Sink projects on this PC with their status, and the nicknames of the accounts that folders can go to.", Annotations: reads},
		func(ctx context.Context, c *client, _ struct{}) (string, error) {
			s, err := c.state(ctx)
			return overview(s), err
		})
	add(server, b, &mcp.Tool{Name: "project_status", Description: "How one project is doing: status, where its folders go, problems, and what the user has to decide.", Annotations: reads},
		func(ctx context.Context, c *client, in inFolder) (string, error) {
			p, err := c.project(ctx, in.Folder)
			return describe(p), err
		})
	add(server, b, &mcp.Tool{Name: "next_sync", Description: "The files that the next sync of a project would save in git.", Annotations: reads},
		func(ctx context.Context, c *client, in inFolder) (string, error) {
			v, err := c.changes(ctx, in.Folder)
			return v.String(), err
		})
	add(server, b, &mcp.Tool{Name: "sync", Description: "Syncs a project both ways and says how it went. Commits everything that changed, pushes it, and syncs the cloud folders. Never settles a conflict by itself.", Annotations: &mcp.ToolAnnotations{DestructiveHint: &no}},
		func(ctx context.Context, c *client, in syncInput) (string, error) {
			waiting, cancel := context.WithTimeout(ctx, syncPatience)
			defer cancel()
			p, err := c.sync(waiting, in.Folder, in.Note)
			if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
				if p, err = c.project(ctx, in.Folder); err == nil {
					return "The sync goes on in the background. Ask for project_status later.\n\n" + describe(p), nil
				}
			}
			if err != nil {
				return "", err
			}
			answer := describe(p)
			if needsUser(p) {
				answer += "\nThis needs the user. Tell them what the question is, and offer show_project."
			}
			if p.Status == "queued" {
				answer += "\nThe user has paused syncing. It goes on when they resume it."
			}
			return answer, nil
		})
	add(server, b, &mcp.Tool{Name: "suggest_destination", Description: "Suggests where a folder should go. The user sees it with the reason in Split Sink and accepts it or not; nothing changes before that.", Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}},
		func(ctx context.Context, c *client, in suggestInput) (string, error) {
			root, err := c.root(ctx, in.Folder)
			if err != nil {
				return "", err
			}
			s := params{"path": in.Path, "to": in.To, "account": in.Account, "reason": in.Reason}
			if err := c.call(ctx, "suggest", params{"root": root, "suggestions": []params{s}}, nil); err != nil {
				return "", err
			}
			return "Suggested. It waits in Split Sink's window for the user to accept or dismiss.", nil
		})
	add(server, b, &mcp.Tool{Name: "show_project", Description: "Brings Split Sink's window to the front at a project, for the user to decide something. Ask the user first.", Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}},
		func(ctx context.Context, c *client, in inFolder) (string, error) {
			root, err := c.root(ctx, in.Folder)
			if err != nil {
				return "", err
			}
			return "The window is open at this project.", c.call(ctx, "show", params{"root": root}, nil)
		})
	return server
}
