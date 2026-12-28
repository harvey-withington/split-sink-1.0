# Privacy policy

*Last changed: 28 December 2026*

Split Sink is a Windows app that copies folders you choose between your PC
and your own Google Drive. It has no server: its developer never receives your
files, your login or anything about how you use the app. The app itself has no
analytics, advertising or crash reporting.

## What the app does with Google data

- **Access:** it asks for one Google permission, `drive.file`. With that it can
  only see and change files and folders in your Drive that were made with
  Split Sink, not the rest of your Drive.
- **Use:** it uploads the folders you choose, downloads them to another PC when
  you ask it to, and checks what it has uploaded
  before, so that it can skip unchanged files and keep old versions of changed
  ones. It doesn't use your data for anything else.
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
  folder names and account nicknames, but no logins or email addresses.

## Other services

- If a project has an online git copy, such as on GitHub, the app uses the Git
  on your PC to send it the versions you save, and to clone a project you ask
  for. Versions carry the name and email
  address in your git settings.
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
