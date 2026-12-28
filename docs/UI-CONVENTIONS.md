# Split Sink UI conventions

This is a contract. Update it in the same change as any shared component,
token or pattern, and keep the prop tables and keyboard behaviour in step
with the code.

## Ground rules

- Svelte 5 runes, typed props via `interface Props`, strict TypeScript,
  never `any`.
- Every user-visible string goes through `t('key')`; keys live in
  `locales/en.json`.
- Colours and sizes are CSS custom properties in `app.css`, defined for
  light and dark. Components never hardcode a colour, and colour is never
  the only signal.
- No component over about 300 lines; extract a child when one grows.
- Errors the user should know about are shown (toast or inline), never only
  logged. No `alert()` or `confirm()`: destructive actions go through
  `ConfirmDialog`.
- Keyed `{#each}` blocks use stable ids, never the index.
- Shared DOM behaviours (click-outside, focus trap, drag) are actions in
  `lib/actions.ts`. Reordering is drag and drop, not up/down buttons.

## Tokens

| Token | Use |
|---|---|
| `--bg` | Window background |
| `--surface` | Panels and cards |
| `--text` / `--text-muted` | Body and secondary text |
| `--border` | Dividers and outlines |
| `--accent` | Primary actions, focus, selection |
| `--on-accent` | Text on `--accent` |
| `--danger` / `--on-danger` | Destructive actions and errors; text on them |
| `--overlay` | Behind a dialog |
| `--radius` / `--gap` | Corners and spacing |

## Components

Views (`src/views/`) fill the window, one at a time; `App.svelte` picks which.
Shared pieces are in `src/components/`:

| Component | Props | Notes |
|---|---|---|
| `ConfirmDialog` | none; driven by `confirmAction({ title, message, confirmLabel, danger? })` | Resolves `true`/`false`; Enter confirms, Escape cancels |
| `Toasts` | none; driven by `showToast(message, kind)` | Errors stay until dismissed |
| `StatusMark` | `status` | A symbol and a word, never colour alone |
| `ProblemText` | `problem` | Words for a problem code from Go |
| `DestinationSelect` | `project`, `path`, `to`, `account`, `accounts` | Where a folder goes; saves at once, asks before large files go to git |
| `ConnectForm` | `state`, `suggested?`, `onconnected?` | Connects a Google account, or says why it can't |

## Behaviours

| Helper | Where | Use |
|---|---|---|
| `attempt(action)` | `lib/ui.svelte.ts` | Every call to Go: shows its error, returns whether it worked |
| `t(key, values)` / `tn(key, count, values)` | `lib/i18n.ts` | Text; `tn` picks the `.one` or `.other` form |

Go sends problems as codes, which `problem.<code>` puts into words. A code
that needs the user to do something gets a button beside it.

## Keyboard

| Keys | Where | Does |
|---|---|---|
| Escape | Dialogs, popovers | Closes the topmost layer only |
