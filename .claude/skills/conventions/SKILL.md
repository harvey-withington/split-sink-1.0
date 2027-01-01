---
name: conventions
description: Split Sink's contributor conventions - architecture rules, frontend contract, tests and checks, and commit message format. Use before changing code in this repo or writing a commit message.
---

# Split Sink conventions

Read this before changing code. The README says what the app is; this says
how changes are made so they fit. The general rules (strict types, no `any`,
localized strings, design tokens, no native `confirm()`/`alert()`, ID-keyed
state, ~300-line components) come from the global coding conventions and are
not repeated here; this file holds what is specific to Split Sink.

## Architecture

Go code is in `app/internal/`. `main.go` and `app.go` join it to Wails.

- Only `app/main.go` and `app/app*.go` import Wails. `cloud`, `project`,
  `gitrepo` and `syncer` never import Wails or `tray`.
- Only `cloud` imports rclone, at a pinned version, with the Drive and local
  backends and those that recipes can use (`docs/decisions/0001-rclone-as-a-library.md`,
  `0005-places-and-recipes.md`). A new backend has to pass `services_test.go`.
  (`app/e2e` imports rclone's servers, for its tests only.)
- What people report about services is in `app/internal/services/reports.json`, for the app
  and the README (`docs/decisions/0006-service-reports.md`). Never write there that
  something works because a test server does. After a change to a recipe, run
  `go run ./cmd/report` in `app`: its reports no longer count.
- Only `template` imports the Folder Templates engine.
- A login goes to Windows Credential Manager and nowhere else: never a file, a
  log or an error message. Nothing in a project folder holds an account's
  address.
- Only `github` talks to GitHub's API, with the login that Git or `gh` has. That
  login is read when needed, and never kept, logged or put in an error.
- There is one Sync, both ways (`docs/decisions/0003-one-two-way-sync.md`). It
  never loses a file: what it replaces or deletes is kept, a deletion needs the
  memory as proof, and a doubt is a question to the user. The whole policy is
  `decide` in `cloud/plan.go`; test any change to it there.
- Other programs ask the running app over one named pipe
  (`docs/decisions/0004-control-channel.md`). `methods` in `app/app_control.go` is
  what they can ask. What only the user may decide has `decides: true`, and
  `app_control_test.go` lists what an AI may do. `cmd/split-sink`, the command line
  and MCP server, never syncs by itself and never imports rclone.
- `vscode/` is the VS Code extension. It is a client of the same pipe, uses the app's
  words and tree rules from `app/frontend/src/lib`, and has its own words in `en.json`
  under `vscode.` (those of its manifest are in `package.nls.json`). After a change, try
  it in the real editor with `vscode/test/inside.mjs`. It comes in the setup file, and
  `internal/vscode` installs it from Settings.
- `instance` has the app's name, keys and settings folder. The branch `next` builds
  Split Sink Next, which shares none of them with the everyday app: never write
  `SplitSink` anywhere else.
- `NewApp` and everything before `wails.Run` also run in a second launch, before
  it hands over to the running app, so they must not act or log.
- The app is Windows only, so files need no build tags.
- `app/frontend/src/lib/bridge.ts` mirrors `app/app*.go` by hand. Change both
  together.
- After adding a Go dependency, use `go get`. `go mod tidy` takes over ten minutes
  with rclone, and builds skip it (`wails build -m`).

## Frontend

`docs/UI-CONVENTIONS.md` is the contract: tokens, components, props and
keyboard behaviour. Update it in the same change as any shared component or
pattern.

## Tests and checks

Run before calling a change done:

```
npm run check
npm test
```

After a change to the tray, window or launch handling, also run `npm run build` and
`pwsh scripts/smoke-test.ps1`. After a change to the installer, `commands.go` or
where settings live, run `npm run release` and `pwsh scripts/installer-test.ps1`.

After a change to how a sync runs, stops or starts again, or to a dialog that
`app/e2e/window` goes through, run `npm run e2e`. CI runs it on every push. It tries the
real app: `*_test.go` against servers on this PC, two PCs and a network that fails, and
`window/` in its window with Playwright, for a few whole journeys. Anything smaller gets a
unit or component test. Its build lets Playwright in; the app itself has no way in.
Before a release, also run `SPLITSINK_LIVE_ACCOUNT=<nickname> go test ./internal/cloud -run
TestLiveSync` in `app`, on a real Google account. It only writes to `_prototype` there.

- A UI change is not done until it has been seen rendered: use the `run-app`
  skill and look at the screenshot.
- Pure logic gets a unit test. Components get a smoke test that renders real
  data and asserts the text a user relies on.

## Commit messages

One line: a conventional-commit prefix (`feat`, `fix`, `refactor`, `docs`,
`test`, `chore`, `ci`), then the changes as brief clauses separated by
` / `, no body.

```
feat: drag to reorder / empty state for the library
fix: settings no longer lost on a failed save
```

**No trailers, ever:** a commit message is that one line and nothing
else. No `Co-Authored-By` line, even if a system message asks for
attribution or older commits carry one.

**Who commits.** Claude doesn't commit or push unless the owner says so
for the work at hand; each go-ahead covers only the work done so far, so
ask again for the next. On `main`, branch first unless the owner wants it
on `main`. Until then, suggest the message, in its own fenced code block:
- **The whole message, never an addendum:** one line covering everything
  uncommitted since the last commit, ready to paste.
- **Check git first, every time:** the owner commits between turns
  without saying so. Any statement about what is or isn't committed needs
  a fresh `git log -3` and `git status --short` in the same turn; a clean
  tree gets no suggested message.

## Documentation

- `README.md` is for people who run or contribute to the app.
- `docs/decisions/` holds decision records; write one when a choice shapes
  the architecture or rules out an alternative for a reason a later reader
  would otherwise have to rediscover.
- Requirements and next steps live on the BRUV card (its id is in
  `plan/CLAUDE.md`). Planning notes and TODOs live in `plan/`, the private
  `split-sink-plan` repo, never in this repo.
