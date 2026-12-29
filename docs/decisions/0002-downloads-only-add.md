# 0002. Downloads only add files, and syncing stays one-way

Status: superseded by [0003](0003-one-two-way-sync.md)
Date: 2026-12-28

## Context

After a git clone, the project file says where each cloud folder is in Drive,
so a second PC can fetch them. Two PCs then upload to the same Drive folder.
Syncing both ways would need to tell a deleted file from one that was never
here, and to settle conflicts in files too large to merge.

## Decision

- Sync now only uploads. Downloading is a separate thing that the user asks for.
- A download only adds files that aren't on the PC. It lists those that differ
  from Drive's, and changes none.
- An upload leaves a file alone if Drive's is newer and differs, and says so. The
  user can choose to upload it anyway; Drive's version then goes to `_previous`.
- Saving a version first gives each cloud folder its place in Drive, or the clone
  wouldn't know where to look.

## Consequences

- No action of Split Sink can lose a file on the PC.
- A second PC with an old copy can't quietly undo the first one's work.
- To take Drive's newer version of a file, the user has to move the local one
  away and download again.
- Files deleted or renamed on one PC stay in Drive, and come back with a
  download on another.
- "Newer" goes by the files' own times, so a PC with a wrong clock can mislead it.
