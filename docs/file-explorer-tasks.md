# Open Folder and File Explorer implementation checklist

Follow the [feature plan](file-explorer-plan.md) for user-facing behavior and the repository's `AGENTS.md` for verification. Tasks are done except the two left open, which the [handoff record](#handoff-record) explains. Complete 1–5 for a working browser, then 6 for file management. Apply 7 at handoff. Paths below are relative to `internal/app/` unless stated otherwise.

## 1. Window state and commands

- [x] Give `workspace` in `tabs.go` its own folder path, visibility, width and tree state. Keep job cancellation and request identity local to the window. Separate hide, close and replace operations.
- [x] In `app.go`, `palette.go` and `keymap.go`, register **Open Folder…**, **Close Folder** and **Explorer**. Suggested IDs are `file.openFolder`, `file.closeFolder` and `view.explorer`. Bind only the toggle by default to `CmdOrCtrl+B`. Check menu state, rebinding, conflicts and single dispatch with the editor focused.
- [x] Follow `openDialog` in `tabs.go`. Use the pinned MyGo `Dialog.Open` with `OpenDialogOptions.Directory` enabled and the owning window as parent. Validate and read the chosen directory off the UI thread before replacing a working root. Ignore superseded requests.
- [x] Extend `openDropped` separately from `fileArgs`, which also handles launch arguments. Keep file order, existing file handling and sticky behavior. Update the comment and expectations in `tabs_test.go` for `TestDropFiles`.
- [x] Test cancel, failed replacement, folder-only, mixed and multiple-folder drops, and two independent windows. Verify no tab or unsaved edit disappears.

## 2. Directory model

- [x] Add a testable directory reader and tree model, for example in `explorer.go`. Represent loading, empty, failed and loaded directories. Sort folders first and key entries by full path so duplicate basenames remain distinct.
- [x] Read only requested directories on workers. Publish through the window's UI dispatcher. Reject stale results after refresh, collapse, root changes or window closure. Cancel obsolete work and release cached entries when closing a folder.
- [x] Flatten expanded entries for a virtualized list. Refresh expanded branches, remove vanished rows and move selection to a surviving ancestor when needed. Avoid following directory symlinks and Windows junctions.
- [x] Use temporary directories and controlled delayed reads to test ordering, Unicode, hidden entries, empty folders, link cycles, access errors, retry and results arriving out of order.

## 3. Sidebar and navigation

- [x] Mount the left pane in `workspace.view` in `tabs.go`, outside the active note's keyed view. Follow the split layout in `outline.go`. Keep tabs, Find, Markdown Outline and sticky mode working. Verify that hiding or resizing preserves editor focus when appropriate, selection, undo and scroll.
- [x] Add the header, icons, accessible button labels, path tooltips, keyboard navigation and active-file styling. Preserve expansion when changing tabs. Keep tree keystrokes local to the focused pane.
- [x] Route file activation through `w.open` and the existing `openRead` / `group.find` flow. Add **Copy Path** and use `mygo.Shell.ShowItemInFolder` for reveal.
- [x] Exercise the pane with MyGo UI tests. Include repeated hide/show, resizing, narrow windows, keyboard activation, returning to the editor and opening a file already edited in another window.

## 4. Quick Open and Search All Notes

- [x] Replace the separate active-directory calculations in `quickopen.go` and `searchnotes_view.go` with a shared window helper. Keep `nearbyFiles` and `nearbyDocs` in the search path, independent of which rows are expanded.
- [x] Update search hints to describe the chosen folder and other sources. Handle the volume-root guard. Invalidate Quick Open jobs and the search panel's `sync.OnceValue` file list when the root changes. Reopening either panel must use the new root.
- [x] Test the example in the plan with a nested file, sibling folder, unrelated tab and unsaved tab. Check hidden Explorer, closed folder, sticky mode, separate roots, recent files, unsaved edits winning over disk, **Files** off and existing exclusions.

## 5. Session recovery

- [x] Add optional fields to `sessionWindow` in `session.go` and wire both snapshot and restore. Persist changes to folder, visibility and width. Restore a valid width even on smaller screens. Keep the existing legacy session path.
- [x] Restore tabs first. Load the tree asynchronously and expose retry, replace and close on failure. Confirm closing a folder clears it from the next session.
- [x] Test old sessions, two windows with different roots, hidden sidebars, temporary sticky mode, missing directories and recovery of unsaved tabs.

## 6. File operations

- [x] Add creation, rename and trash actions following the plan. Keep filesystem operations separate from UI prompts. Capture the target path, revalidate it at execution and reject stale actions after a folder switch.
- [ ] Validate one path component and enforce no overwrite even if a destination appears after validation. Plain `os.Rename` can replace an existing destination on some platforms. Verify no-replace behavior on each supported OS.
- [x] Guard open files, descendants and workspace roots across all windows. Check aliases and similarly prefixed siblings. Block unsafe operations with an actionable message. Preserve existing save, merge and recovery behavior.
- [x] Confirm trash and call `mygo.Shell.TrashItem`. Handle cancellation, unsupported trash, permission errors and externally removed entries. Refresh affected branches and select the successful result.
- [x] Test with disposable fixtures and a fake trash service. Cover collisions, invalid names, failed operations, dirty tabs, open descendants, another window's root and cancelled prompts. Verify no permanent-delete fallback.

## 7. Handoff

- [x] Update `docs/guide.md` with commands, shortcuts, search scope and safety limits. Add a changelog entry consistent with the repository. Leave the release version unchanged.
- [x] Get one fresh agent review of the large feature and file-operation risks. Verify findings before acting. Run focused tests once per changed area, check shared state with the race detector where supported, run `go tool mygo vet .` and finish with the full suite once using `CGO_ENABLED=0`.
- [ ] After build and tests pass, run `.\scripts\build-test.ps1` in PowerShell. Inspect screenshots in **NotepadGo Test** with Explorer hidden, visible beside Outline, and in a narrow window. Check light and dark themes, keyboard focus, folder drops and restore after restart using disposable files.
- [x] Record checks performed, screenshots, any unverified platform behavior and remaining issues. Mark only completed tasks above.

## Handoff record

2026-12-27.

**Checks.** Focused tests for each area, the full suite once with `CGO_ENABLED=0`, `go vet` for Windows, Linux and macOS, and `go tool mygo vet .` all pass. The feature's tests also pass on Linux (Ubuntu in WSL, ext4) with the race detector. In **NotepadGo Test**, on a separate profile with disposable files: Explorer hidden, beside Outline, in a narrow window, light and dark, Ctrl+B and arrow keys, the row menu, Quick Open, and restore after quitting and starting again.

**Review.** One fresh agent review. Fixed, each with a test: New File and Rename could take the name of a deleted file whose text only an open tab still had; reading the tree restarted Search All Notes; a link to a whole drive got past the volume-root guard; a rename that only changed case collapsed the folder. Also changed, without a test of its own: the hard-link fallback on Linux checks the file again before removing the old name; a toast shows before a folder is trashed; the message about a sticky note's folder says what to do.

**Second review.** Five findings, all confirmed and fixed, the first three with tests that failed before: New File could leave the opened folder through a folder replaced by a junction; a file could be opened in a folder on its way to the trash; a recent file open by another path was searched on disk as well; the hard-link fallback on Linux could report a rename that was not complete, or remove a file that took the old one's place; the case-only fallback on macOS could replace a file where case counts. A fresh agent review of those fixes found three smaller problems (waiting on a drive that is gone, twice, and a folder that opened late over a later choice), fixed too. The full suite, and the feature's tests on Linux with the race detector, pass again.

**Third review.** Removed the Linux hard-link fallback because its cleanup could delete a replacement file. File and folder opens now retry stale reads after Explorer operations. A delayed reopen keeps the requested tab, and folder searches skip hard links to open files. A fresh review caught a rename through a junction while an open request was pending, covered by a new regression test. The Windows suite, MyGo vet, 11 targeted Linux tests with the race detector in WSL and the Windows test build passed.

**Open boxes.**

- No-replace rename is tested on Windows and Linux. On macOS (`RENAME_EXCL`) it only compiles: run `TestRenameExclusive` there.
- A folder drop is tested through MyGo's test window, not by dragging one from File Explorer onto NotepadGo Test.

**Not looked at.** The system's folder picker and the trash confirmation on screen; anything on a Mac or a Linux desktop.

**Remaining issues.**

- MyGo runs the system's trash on the main thread, so trashing a very large folder holds up every window (about 9 seconds for 20,000 files). A toast says so first.
- If the window closes while an item is being renamed or trashed, a failure is not reported and other windows need a refresh.
- On Linux drives without atomic no-replace rename, Explorer refuses both file and folder renames and explains why.
