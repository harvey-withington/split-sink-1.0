# 0005. Other services, by recipe

Status: accepted
Date: 2026-12-30

## Context

Google Drive isn't enough for everyone: work can ask for S3, a NAS or a server.
rclone reaches many services, and the sync itself is the same for all. What
differs is what to ask the user, what a service can tell about its files, and
how sure we can be that it is still the same place.

## Decision

- **A recipe describes a service.** It is a small YAML file: which rclone backend,
  which options are set and which are asked. S3, SFTP, WebDAV, FTP and a folder
  or network share come with the app, in `app/internal/cloud/recipes`. The words
  in the form are the recipe's own, so they are not in the locales.
- **Recipes hold no code and can come from anyone.** `backends` in `recipe.go`
  lists what a recipe may set or ask. Options that run a program, or turn off a
  security check, are refused. A recipe from someone else does nothing
  until the user has seen its settings and allowed it, and again after a change.
- **Google Drive has no recipe.** It keeps its own sign-in.
- **Every answer goes to Windows Credential Manager,** not only the passwords.
  `accounts.json` has the nickname, the service and the server or folder.
- **A place is marked** with `Split Sink/place.json`, and no sync starts without
  finding the right one. It is checked again before a deletion here. A share that
  isn't connected or another USB drive under the same letter would otherwise look
  like a place where every file was deleted.
- **An SFTP server's key is remembered** when it is first connected. Another one
  is refused.
- **What a service can't tell is found out.** Without a checksum there, a change is
  seen by size and time, and two files are only called the same after both are read.

## Consequences

- Every sync test runs against every service, with rclone's own servers on this PC
  (`services_test.go`). A new backend needs an entry there.
- A change that keeps a file's size, made less than a second after the last sync, can go
  unseen on SFTP, WebDAV and FTP until the file changes again.
- A service that signs in in the browser, such as Dropbox, needs an app registered
  with it and code of its own.
