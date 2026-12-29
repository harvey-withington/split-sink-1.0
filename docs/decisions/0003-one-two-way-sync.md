# 0003. One Sync, both ways, with a memory

Status: accepted, replaces [0002](0002-downloads-only-add.md)
Date: 2026-12-29

## Context

Uploading, downloading, replacing newer files and saving versions were
separate buttons, and the user had to know which one to use when. The app should
be set up once per project; after that, Sync should make sure that the files
are safe in the places the user chose. The only thing to ask about is a file that
changed in two places.

## Decision

- There is one Sync. It works both ways, for Drive and for git.
- **Drive:** each PC remembers what the files were like when it and Drive last had
  the same ones. A side that differs from that has changed. Changed or
  deleted on one side is done on the other; changed on both is a conflict. A
  change beats a deletion.
- The memory is in the project, in `.split-sink/local`, which git ignores. It
  belongs to these very files: it moves with them, and a new clone has none.
  Without a memory nothing is deleted, and files that differ are conflicts.
- **Git:** Sync saves a version, with the user's note or one of its own, then
  merges the online copy's and pushes. A folder in the cloud leaves git by
  itself once all of it is there.
- **Conflicts:** neither side is touched until the user keeps one or both.
- **Deletions:** a folder that lost all its files on one side is a question too, not
  a deletion.
- Whatever is replaced or deleted is kept: in Drive under `_previous`, on the PC in
  `.split-sink/local/previous`, and for git in its history.
- **Empty folders:** Sync puts a hidden `.gitkeep` in each, as neither git nor the
  comparison with Drive sees folders. It goes when something else is in the
  folder. Only files with the app's own text in them are ever removed.

## Consequences

- Deleting a file on one PC deletes it on the others when they sync.
- Old copies pile up, as nothing removes them yet.
- A file that is renamed or moved is uploaded again.
- The app only sees what it uploaded itself: files that were added on Drive's
  website stay there. So do Drive folders whose files were all deleted.
- Files over GitHub's 100 MB are left out of versions, and the project says so.
