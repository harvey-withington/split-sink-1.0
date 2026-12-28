# Split Sink

One project folder, synced to all the right places.

A Windows tray app for projects that mix small files and huge ones. Right-click
a folder, choose where it goes, and it stays out of git and is copied to Google
Drive.

**Status:** in development. There is no release yet.

## Install

Download the latest release from
[GitHub Releases](https://github.com/harvey-withington/split-sink-1.0/releases/latest).

<!-- Installer vs portable, first-run warnings (e.g. SmartScreen on unsigned builds), where settings live. -->

## Use

<!-- The two or three things people do first. -->

## Building

Requirements: Windows, Go 1.26, Node 20 or later (CI uses 24) and the
[Wails CLI](https://wails.io) v2.10.1.

```powershell
npm run dev        # run the app with hot reload
npm run build      # build it
npm run check      # type checks and linters
npm test           # tests
npm run website    # landing page on http://localhost:5180
pwsh scripts/smoke-test.ps1   # after a build: tray, window and second launches
```

VS Code tasks and CI call the same npm scripts.

To connect a Google account, the app needs a Google OAuth client of type
**Desktop app**, with the Drive API enabled. Save its JSON file as
`%APPDATA%\SplitSink\google-client.json`. Keep the same client for good: Drive
only shows the app files that were uploaded with it.

| Folder | What |
|---|---|
| `app/` | The app: Go and Wails, with a Svelte window in `app/frontend/` |
| `website/` | The landing page, published to GitHub Pages by `.github/workflows/deploy-pages.yml` |
| `docs/` | UI conventions and decision records |
| `scripts/` | Build and dev helpers |

## Privacy

Split Sink has no server and collects nothing. See the [privacy policy](PRIVACY.md).

## Licence

MIT
