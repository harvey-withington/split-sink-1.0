# Split Sink UI conventions

This is a contract. Update it in the same change as any shared component,
token or pattern, and keep the prop tables and keyboard behaviour in step
with the code.

Split Sink is a sibling of Folder Templates: same tokens, rail, cards and
buttons. Its folding lists and settings work as in UNCLI and BRUV.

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
- Shared DOM behaviours are attachments in `lib/attachments.ts`. Reordering is drag and drop, not up/down buttons.

## Tokens

Dark is the default; `[data-theme='light']` on `<html>` is light. The theme
(Match Windows, Dark, Light) is kept on this PC by `lib/theme.svelte.ts`.

| Token | Use |
|---|---|
| `--bg-base` / `--bg-surface` / `--bg-elevated` | Rail / content / cards, dialogs |
| `--bg-subtle` / `--bg-subtle-hover` | Buttons and rows; the same under the pointer |
| `--bg-overlay` / `--shadow` | Behind and around a dialog |
| `--border` / `--border-muted` / `--border-hover` | Controls / dividers and cards / under the pointer |
| `--text-primary` / `--text-body` / `--text-secondary` / `--text-muted` | Titles / text / hints / icons and what can't be changed |
| `--accent` / `--accent-hover` / `--accent-light` / `--accent-glow-3` | Primary buttons and focus / hover / text on a tint / the tint |
| `--danger` / `--danger-text` / `--warning-text` | Destructive buttons / errors / needs the user |
| `--success-text` | Something just worked, such as a copy |
| `--on-color` | Text on `--accent` and `--danger` |
| `--radius` / `--radius-card` / `--gap` / `--duration` | Corners, spacing, transitions |

Shared classes in `app.css`: `.page` (a view that asks one question), `.card`,
`.row`, `.check`, `button.primary`, `button.danger`, `button.icon`. Icons come
from `@lucide/svelte/icons/<name>`, one import each: the package's index loads
every icon and makes the tests take minutes.

## Components

`App.svelte` shows the rail and one view (`src/views/`). `SettingsDialog` opens
over it. Shared pieces are in `src/components/`:

| Component | Props | Notes |
|---|---|---|
| `Rail` | `settingsOpen`, `onprojects`, `onsettings` | The icons at the left |
| `ProjectCard` | `project`, `accounts`, `suggestions`, `open`, `reveal`, `ontoggle`, `onsettings` | Folds to a one-line summary with the one Sync button. Loads nothing until it is open and on screen: there can be hundreds |
| `ProjectGone` | `project`, `problem` | In place of all of a project that was moved, decoupled (no `.split-sink`) or deleted: use its new place, remove it from the list, or repair it. The app never decides which |
| `FolderTree` | `project`, `accounts`, `active` | Folders load when opened. Only exceptions to git stand out. A folder that isn't on this PC keeps its place, dimmed, and says more when opened: nothing about a folder is shown outside the tree |
| `Suggestions` | `root`, `suggestions`, `accounts`, `onconnect` | Where folders could go and why, from the app's own look at the files or from an AI tool. Nothing changes until the user accepts, all at once or one by one |
| `FolderStatus` | `root`, `folder`, `accounts`, `missing?` | Progress, problems, conflicts, a folder that lost its files, and files that are in use or still in git. `missing` isn't an error by itself: it is normal after a clone. *Find the folder…* is there only when it may have been renamed on this PC |
| `Conflicts` | `root`, `folder`, `files`, `place` | Files that changed here and in `place`, or in git when `folder` is "": keep this one, that one or both, for one file or all |
| `PathActions` | `path`, `tabbable?` | Open in Explorer and Copy path. Goes beside every folder and full or partial path on screen |
| `CopyButton` | `text`, `kind`, `tabbable?` | Copies a path, a web address or a command, and is a green tick for a moment after. A path gets it from `PathActions` |
| `PathLine` | `path`, `label?` | A full path on a line of its own, with its `PathActions` |
| `FileList` | `title`, `folder`, `files` | Files that need a mention, folded under a line that says why |
| `DestinationSelect` | `project`, `path`, `to`, `account`, `accounts` | Where a folder goes; saves at once, asks before large files go to git |
| `GitChanges` | `project`, `active`, `note` (bindable), `onsync` | What the next sync saves in git, and an optional note. Enter syncs |
| `OnlineCopy` | `project`, `address`, `onThisPC`, `onconnected` | Shows where the online copy is. Creates one on GitHub or connects one that exists, also in place of another, then syncs |
| `FoldToolbar` | `single`, `disabled?`, `onexpand`, `oncollapse`, `ontogglemode` | Beside any list that folds, with an `Accordion` |
| `SettingsTabs` | `tabs`, `active`, `onselect` | |
| `SettingsFold` | `id`, `title`, `summary`, `warn?` | A section of a settings tab; the summary says how it is set |
| `VSCodeSettings` | none | Installs or updates the VS Code extension, or says what is missing. In `views/settings` |
| `ConfirmDialog` | none; driven by `confirmAction({ title, message, confirmLabel, danger? })` | Resolves `true`/`false`; Enter confirms, Escape cancels |
| `Toasts` | none; driven by `showToast(message, kind)` | Errors stay until dismissed. An open dialog holds its own, or they couldn't be clicked |
| `StatusMark` | `status` | A symbol and a word, never colour alone |
| `ProblemText` | `problem` | Words for a problem code from Go |
| `ConnectForm` | `state`, `suggested?`, `onconnected?` | Connects Google Drive or, by its recipe, another service. Says why it can't |
| `TemplateForm` | `folder`, `template`, `accounts`, `ondone`, `oncancel` | Makes a project from a template. Says which folder it will be before anything is made |
| `PlaceFields` | `questions`, `answers` (bindable), `disabled` | A field for each question of a recipe, with the recipe's own words |
| `ServiceTried` | `service`, `variant`, `ask?` | Whether anybody has reported that a service works; `ask` adds *It worked* and *It has issues*, which open a filled-in form on GitHub. Nothing for a recipe from others |
| `ServiceList` | none | Every service with its `ServiceTried` |
| `SharedRecipes` | none | Recipes from others: what each does, and *Allow*. Nothing works before that |
| `GoogleClient` | `state` | Whether the Google client file is there, and where it goes |

## Behaviours

| Helper | Where | Use |
|---|---|---|
| `attempt(action)` | `lib/ui.svelte.ts` | Every call to Go: shows its error, returns whether it worked |
| `oneAtATime(action)` | `lib/ui.svelte.ts` | For a look at the project that is asked for often: never two at once, and once more if asked meanwhile. In an `$effect`, call it in `untrack`, or every progress report of a sync runs it again |
| `t(key, values)` / `tn(key, count, values)` | `lib/i18n.ts` | Text; `tn` picks the `.one` or `.other` form |
| `fullPath(root, path)` | `lib/tree.ts` | The Windows path of a folder or file in a project |
| `Accordion` | `lib/accordion.svelte.ts` | What is open in a list that folds, one at a time or many |
| `onScreen(callback)` | `lib/attachments.ts` | Whether an element is on screen |

Everything the window does with folders can also be done from Explorer's menu
(`app_explorer.go`). Each choice there brings the window to the front, at the
project it is about, and says what was done in a toast. The end of a sync is also
told in a notification, as the window may be behind others by then.

*Add a project…* is one form, `views/AddView`, wherever it is opened from: a folder
and, if the project is online already, its address. Explorer fills in the folder. If the
folder is a Folder Templates template, the template's form takes the place of the address.

The user sets a project up once, and then only needs Sync. Don't add a button for a
step that Sync could take by itself; add a question only where a wrong guess could
lose work, and say in it what is kept.

Go sends problems as codes, which `problem.<code>` puts into words. A code
that needs the user to do something gets a button beside it.

## Keyboard

| Keys | Where | Does |
|---|---|---|
| Escape | Dialogs, popovers | Closes the topmost layer only |
| Up, Down, Home, End | Folder tree, settings tabs | Moves between rows or tabs |
| Right, Left | Folder tree | Opens or closes a folder, or goes into or out of it |
| Enter, Space | Folder tree | Opens or closes a folder |
