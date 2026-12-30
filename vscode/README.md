# Split Sink for VS Code

See where each folder of your project goes, and sync it without leaving the editor.

[Split Sink](https://github.com/harvey-withington/split-sink-1.0) keeps one project
folder in sync with all the right places: small files through git, big ones through
Google Drive, S3, a NAS and others. This extension works with the Split Sink app on
the same PC, which does the syncing and holds your logins.

- **The Split Sink view** shows the project's folders, where each goes and how it is
  doing. The pencil on a folder changes where it goes.
- **Sync…** asks what changed, and syncs the project both ways. You can leave the note
  empty. It is in the view, in the status bar and in the Command Palette.
- **Open the Split Sink app** is for everything else: accounts, conflicts and settings.

**Sync also uses git.** It saves every change in the project, staged or not, and pushes
it. If you commit by hand in the Source Control view, do that before you sync.

## Settings

| Setting | What |
|---|---|
| `splitSink.app` | The full path of the app, if it isn't where the installer puts it, such as the portable one |

The extension collects nothing, and talks only to the app on your PC.
