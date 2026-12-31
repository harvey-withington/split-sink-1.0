# 0006. People say which services work

Status: accepted
Date: 2026-12-31

## Context

Split Sink supports more services than its maintainer has accounts with. The
tests run against servers on the same PC, which don't have the quirks of the real
ones. Leaving a service out for that would help nobody, and saying nothing would make it
look tested.

## Decision

- **A service is untested until somebody says it works.** The app shows that where an
  account is connected and in a list in Settings; the README has the same list. S3 and WebDAV
  have a line for each kind, as they differ.
- **The newest report decides,** and only counts for the recipe it was made with.
  Google Drive and git have no recipe, so theirs always count.
- **A report is an issue on GitHub,** as in UNCLI. The app opens the form with everything
  filled in but what happened, and the user sends it. It names no account, server or folder.
- **A workflow turns the issue into a change** to `app/internal/services/reports.json`
  and the README, with `app/cmd/report`, and a maintainer merges it. The issue's text is
  data: nothing in it is run, and only known services and plain versions get through.
- **The app has the list built in,** and gets the newest from GitHub when it is first shown.

## Consequences

- The app downloads one public file from GitHub. The privacy policy says so.
- Reporting needs a GitHub account.
- One wrong report can change what everybody sees, so the maintainer has to look before merging.
