# Privacy policy

*Last changed: 31 December 2026*

Split Sink is a Windows app that keeps folders you choose the same on your PC
and in your own Google Drive. It has no server: its developer never receives your
files, your login or anything about how you use the app. The app itself has no
analytics, advertising or crash reporting.

## What the app does with Google data

- **Access:** it asks for one Google permission, `drive.file`. With that it can
  only see and change files and folders in your Drive that were made with
  Split Sink, not the rest of your Drive.
- **Use:** when you sync, it compares the folders you choose with what it uploaded
  before. It uploads, downloads and deletes files so that both are the same, and
  keeps old copies of what it replaces or deletes. It doesn't use your data for anything else.
- **Sharing:** your files and login go straight between your PC and Google.
  They are not sold or passed on to anyone, or used for advertising or to train
  AI models.

Split Sink's use of information received from Google APIs adheres to the
[Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy),
including the Limited Use requirements.

## What is kept on your PC

- **Your Google login,** in Windows Credential Manager. The app never asks for
  your Google password; you sign in on Google's own page in your browser.
- **Settings and a log,** in `%APPDATA%\SplitSink`, or a `data` folder beside the
  portable app. They hold account nicknames, project names and folder paths, but
  no logins.
- **Project settings,** in a `.split-sink` folder in each project. They hold
  folder names and account nicknames, but no logins or email addresses. Its
  `local` folder stays on your PC: it holds the names, sizes and times of synced
  files, and old copies.

## Other services

- If a project has an online git copy, such as on GitHub, the app uses the Git
  on your PC to clone the project, get its versions and send yours when you
  sync. If you ask it to create a repository on GitHub, it uses the
  GitHub login that Git, or GitHub's `gh` tool, has on your PC. It sends that login
  only to GitHub, along with the name you choose, and doesn't keep it. Versions carry the name and email
  address in your git settings.
- When you look at your accounts in Settings, or connect one, the app downloads the public
  list of which services people have got to work, from GitHub. It sends nothing about you
  or your accounts. *It worked* and *It has issues* open a public form on GitHub in your
  browser, with the service and the versions of Split Sink and Windows filled in. Nothing is
  sent until you send it there.
- The app's window is drawn by Microsoft Edge WebView2, a part of Windows that
  is covered by Microsoft's own privacy statement.

## Removing your data

- **Disconnect** an account in Settings to delete its login from your PC.
- To withdraw the app's access as well, remove Split Sink at
  [myaccount.google.com/connections](https://myaccount.google.com/connections).
- Files in your Drive are yours. They stay until you delete them there.

## Changes and questions

Changes to this policy are published on this page, and its history is public.
For questions, open an issue at
[github.com/harvey-withington/split-sink-1.0](https://github.com/harvey-withington/split-sink-1.0/issues).
Issues are public, so leave out anything private.
