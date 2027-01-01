# Split Sink

One project folder, synced to all the right places.

A Windows tray app for projects that mix small files and huge ones. Right-click
a folder, choose where it goes, and Sync keeps it the same in Google Drive and on
all your PCs. Everything else goes to git.

**Status:** beta. It works, but expect rough edges, and keep another copy of anything
you can't lose. Google Drive and GitHub are in daily use. The other services are
[mostly untested](#which-services-work), and you can help with that. Please [report problems](https://github.com/harvey-withington/split-sink-1.0/issues).

## Install

Download the newest version from
[GitHub Releases](https://github.com/harvey-withington/split-sink-1.0/releases).

| File | What |
|---|---|
| `SplitSink-…-setup.exe` | Installs the app for you only, without administrator rights. Run a newer one to update |
| `SplitSink-…-portable.zip` | Unzip it anywhere and run `SplitSink.exe` |

- **Needs:** 64-bit Windows 10 or 11, and [Git for Windows](https://git-scm.com/downloads/win)
  for everything that doesn't go to Drive.
- **Windows may warn you** the first time, as the files aren't signed: choose
  **More info > Run anyway**. `SHA256SUMS.txt` lets you check a download.
- **Settings** are in `%APPDATA%\SplitSink`, or for the portable app in a `data`
  folder beside it. Google logins are in Windows Credential Manager for both.
- **Uninstalling** keeps your projects, your files in Drive and the settings. To
  remove a Google login too, choose **Disconnect** in Settings first. For the
  portable app, turn off its Explorer menu and Start with Windows in Settings
  before you delete the folder.

## Use

1. Connect a Google account in Settings. The Explorer menu is there too, if you
   didn't choose it in the setup.
2. Right-click your main project folder and choose **Split Sink > Add a project…**.
   On Windows 11 it is under **Show more options**.
3. Everything goes to git unless you say otherwise: right-click a folder in the
   project to send it to Google Drive or nowhere.
4. Choose **Sync now**, and do that again whenever you like.

If you choose a [Folder Templates](https://github.com/harvey-withington/folder-templates-2.0)
template in **Add a project…**, it asks the template's questions and makes a new project
from it.

The window does the same, with all your projects and their folders in one place.

### What Sync does

It works both ways, for Google Drive and git alike:

- What you changed, added or deleted here goes there, and the other way round.
- If a file changed in both places, Split Sink asks which one to keep, or both.
- If a whole folder has lost its files, it asks before deleting anything.
- Files that are replaced or deleted are kept: in Drive in `Split Sink/_previous`, on
  the PC in the project's `.split-sink/local/previous`, and for git in its history.
- Empty folders are synced too, with a small hidden `.gitkeep` file in them. It goes
  once the folder has files.
- For git it saves a version, gets the versions from the online copy and sends its
  own. You can say what changed, but don't have to.

Files you add on Google Drive's website aren't synced: Google only shows
Split Sink what it uploaded itself.

### An online copy

A project in git needs an online copy to be safe, and to reach your other PCs. Under
**Everything else, in git** in the window, choose **Create it on GitHub…**, or
**Use an existing address…** for an empty repository anywhere. For GitHub, Split Sink
uses the login that Git has, or that of the `gh` tool. If there is none, Git opens a
window to sign in. **Change…** moves a project to another online copy.

### In VS Code

Settings, General has a button that installs the VS Code extension, which comes with the
app. It shows where a project's folders go, and syncs from the editor. After an update of
Split Sink, the same place says if the extension has one too.

### On another PC

The project file goes to git with everything else, and says which folder is where in
Drive. So on another PC:

1. Connect the same Google account, with the same nickname.
2. Choose **Add a project…**, in the window or in Explorer's menu, and give a folder
   and the address of the repository. Its Drive folders come with it.

## Building

Requirements: Windows, Go 1.26, Node 20 or later (CI uses 24) and the
[Wails CLI](https://wails.io) v2.10.1.

```powershell
npm run dev        # run the app with hot reload
npm run build      # build it
npm run check      # type checks and linters
npm test           # tests
npm run e2e        # the real app: interrupted syncs, two PCs, and its window. 5 minutes
npm run release    # check, test, then the setup file and portable zip in dist/
npm run publish-build   # the setup file, numbered, on a server of your own
npm run icons      # every icon file, after a change to icon/*.svg
npm run website    # landing page on http://localhost:5180
pwsh scripts/smoke-test.ps1       # after a build: tray, window and second launches
pwsh scripts/installer-test.ps1   # after a release build: install, update, uninstall
```

VS Code tasks and CI call the same npm scripts. `npm run release` also needs
PowerShell 7 and [NSIS](https://nsis.sourceforge.io) on the PATH.

To release, set `productVersion` in `app/wails.json`, commit, and push a tag
such as `v1.0.0`. GitHub Actions does the rest. Running its Release workflow by hand
is a rehearsal that publishes nothing.

Released versions come with a Google client, which identifies the app to
Google. It is the repository secret `GOOGLE_CLIENT`, and is never in the code.
Your own builds need one of yours: create an OAuth client of type **Desktop
app** in the Google Cloud console, with the Drive API enabled, and save its JSON
file as `%APPDATA%\SplitSink\google-client.json`. Keep the same client for good:
Drive only shows the app files that were uploaded with it.

| Folder | What |
|---|---|
| `app/` | The app: Go and Wails, with a Svelte window in `app/frontend/` |
| `vscode/` | The VS Code extension, which asks the running app. `npm run extension` packs it into `dist/` |
| `website/` | The landing page, published to GitHub Pages by `.github/workflows/deploy-pages.yml` |
| `icon/` | The icon's two drawings, for large and small sizes |
| `docs/` | UI conventions and decision records |
| `scripts/` | Build and dev helpers |

## Recipes

Settings, Accounts connects Google Drive, S3 and everything like it, SFTP, WebDAV, FTP, and
a folder on a NAS or USB drive. Each but Google Drive is a **recipe**, a small file
that says how to connect. The ones that come with the app are in
[`app/internal/cloud/recipes`](app/internal/cloud/recipes). To add a service, copy one,
give it another `id`, put it in the folder that Settings shows and allow it there.
Recipes that others can use are welcome as pull requests.

```yaml
id: acme
name: Acme storage
about: Storage in Example City.
backend: s3                 # or sftp, webdav, ftp, local
options:                    # settings of rclone's backend that are always the same
  provider: Other
  endpoint: https://s3.acme.example
ask:                        # and those the user fills in
  - option: folder          # where the files go; every recipe asks for it
    label: Bucket
  - option: access_key_id
    label: Access key ID
    kind: secret            # or folder, choice (with choices), check; plain text without
  - option: secret_access_key
    label: Secret access key
    kind: secret
```

A recipe can't run anything, and only sets what
[`recipe.go`](app/internal/cloud/recipe.go) lists.

## Which services work

Split Sink is open source and relies on the people who use it. Nobody has an account with
every service. The storage services pass the automated tests, against servers on the same PC
that stand in for the real ones; whether the real ones work is for those who use them to say.
**Untested** means that nobody has yet, not that it is known to fail.

If you use one, choose **It worked** or **It has issues** beside it in Settings, Accounts.
That opens a [form](https://github.com/harvey-withington/split-sink-1.0/issues/new?template=service.yml)
on GitHub, filled in, and the list below and in the app follows from it. After a change to a
service's recipe it is untested again.

<!-- services: made by app/cmd/report -->
| Service | Kind | Status | Last report |
|---|---|---|---|
| Google Drive |  | Works | 2026-12-31 |
| Folder or network share |  | Untested |  |
| S3 | AWS | Untested |  |
| S3 | Cloudflare | Untested |  |
| S3 | Backblaze | Untested |  |
| S3 | Wasabi | Untested |  |
| S3 | DigitalOcean | Untested |  |
| S3 | Minio | Untested |  |
| S3 | Other | Untested |  |
| SFTP |  | Untested |  |
| WebDAV | nextcloud | Untested |  |
| WebDAV | owncloud | Untested |  |
| WebDAV | infinitescale | Untested |  |
| WebDAV | fastmail | Untested |  |
| WebDAV | rclone | Untested |  |
| WebDAV | other | Untested |  |
| FTP |  | Untested |  |
| Git | GitHub | Works | 2026-12-31 |
| Git | GitLab | Untested |  |
| Git | Bitbucket | Untested |  |
| Git | Other | Untested |  |
<!-- /services -->

## Privacy

Split Sink has no server and collects nothing. See the [privacy policy](PRIVACY.md).

## Licence

MIT
