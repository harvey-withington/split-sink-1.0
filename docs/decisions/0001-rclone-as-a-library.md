# 0001. rclone as a library, with our own login storage

Status: accepted, after an upload to a real Google account
Date: 2026-12-28

## Context

Split Sink needs reliable copying to Google Drive with progress. rclone does
that, either as a Go library or as a separate `rclone.exe`. rclone normally
keeps logins in `rclone.conf`, and its own sign-in needs port 53682 free.

## Decision

rclone is built in at a pinned version, with only the backends it needs: Drive, local and
those of [0005](0005-places-and-recipes.md).

- rclone's configuration storage is replaced by `app/internal/cloud/storage.go`,
  which keeps each login in Windows Credential Manager. The user's own rclone
  setup is never read or changed.
- We sign in to Google ourselves, on a free loopback port, and hand rclone the
  login. rclone refreshes it and gives it back to our storage.

## Consequences

- One 26 MB program, with nothing to unpack or keep in step.
- Progress comes straight from rclone's counters.
- rclone's configuration is global to the process, so there is one `Cloud` at a
  time.
- rclone promises no stable Go API, so each upgrade needs the tests run.
- rclone decides the minimum Go version (1.26 for v1.76), and makes
  `go mod tidy` very slow.
- If this fails in practice, the fallback is to ship `rclone.exe` and run it
  hidden.
