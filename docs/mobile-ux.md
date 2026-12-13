# NotepadGo for phones

**Native preview · iOS and Android · local first**

The native implementation lives in [internal/app/mobile.go](../internal/app/mobile.go) and the adjacent mobile files. Build instructions are in the [README](../README.md#mobile-preview). The design and validation goals below describe the target experience. The HTML sketch remains a separate concept.

[Open the interactive concept](mobile-preview.html) in a browser from the checkout. Try creating a note, returning to Notes, searching for a line, and switching the same text to Paper Mode. The preview holds sample edits in memory until reload. It illustrates the layout and navigation only.

## Product decision

Make **capture** and **resume** the two shortest paths. One tap from Notes starts typing. A returning writer sees the last document at the previous line, with the keyboard down. One tap in the text continues editing. Keep a visible New note action in both places.

Use one library called **Notes**. It replaces the tab strip, Quick Open and the separate sticky windows on a phone. Pinned notes stay at the top. Opening a note never closes another or discards its history. No account, folder setup or title field stands between launch and typing.

## What the writer sees

These screenshots come from the [beta.2 iPhone Simulator run](https://github.com/culuagrok/NotepadGo/actions/runs/49153142563).

<img src="mobile-ios-checklist.png" width="290" alt="Checklist with Vietnamese and Japanese text and the formatting row above the keyboard"> <img src="mobile-ios-backup.png" width="290" alt="Backup and restore sheet with ZIP export and restore actions">

| Moment | Layout and behavior |
| --- | --- |
| First launch | Show “Start your first note” with **Open**, **Import** and **New note**. The archive button beside Trash opens **Backup & Restore**. |
| Browsing | Search titles and text above a single list. Pinned first, then most recently edited, with no duplicates. Show a title, one line of context and the last edit time. A match in the body replaces the snippet with the matching line. Empty results offer Clear search. Preserve query and scroll on return. |
| New note | Focus the blank editor and raise the keyboard immediately. Use the first nonblank line as the display title until renamed. A custom title is metadata. Never insert it into the file. Drop only untouched empty drafts on exit. |
| Reading | Top row has Back to Notes, title, local save status and More. Keep **Find**, **Paper** and **New note** within thumb reach at the bottom. A tap in text places the caret there. Scrolling alone never starts editing. |
| Writing | Place a horizontally scrollable Markdown toolbar above **Undo**, **Redo**, **Find** and **Done**. Formatting retains focus and supports undo. Done dismisses input and retains position. In reading mode, tapping a checklist box keeps the keyboard closed. |
| Finding | Replace the action row with a query, current/total count, previous, next and close. Start with selected text when available. Wrap in both directions. On close, keep the current match in view and restore the previous keyboard state. Show “No matches” and disable stepping when empty. |
| More | Show note details, Rename, Pin or Unpin, Share text, Export a copy and Move to Trash. Offer Save to original only for files opened with write access. Confirm replacement and permanent deletion. |

**Back behavior** follows the visible layer. Dismiss the top sheet or system keyboard first, then Find, then the document. Back from Notes follows the system. Provide visible alternatives to edge gestures and long presses. Switching documents restores each selection, scroll anchor, mode and in-memory undo stack independently.

## Visual direction

- Use the system appearance by default. Keep the owl on the library screen, the accent on actions and the editor free of ornament. The concept uses the warm icon palette and a green action color from the Mint family.
- Start with 16 logical units of side padding, 8-unit spacing, 48 × 48 minimum targets, 17-unit body type and roughly 1.5 line spacing. Follow system text scaling. Default to soft wrap, including long URLs. Use a monospace face for code.
- Paper Mode is a per-note view. Start with ruled paper and the bundled Patrick Hand font. Scale the ruling with line height. Preserve text, caret, undo and the prior display mode on toggle. Keep a plain-text fallback for missing glyphs. The Paper theme and Paper Mode remain independent.
- Under 720 logical units wide, show one pane. At 720 or wider, try a 280-unit Notes pane beside the editor only if at least 440 units remain. Collapse on narrow split screens or large type. Resizing must never create a second editor for the same note.
- At large text sizes, allow rows to grow, move secondary actions into More and expand sheets to full height. Label every icon, announce save errors and match counts, and return focus to the triggering control. Never rely on color, animation or a gesture alone.

## Local drafts and external files

Treat these as different promises. **Saved on device** means the latest revision is durable in app storage. **Exported a copy** means the system accepted a separate file. Editing the local copy later leaves the original alone.

1. **Import** opens the system picker. Decode the temporary copy with [internal/textfile](../internal/textfile/file.go), retain its name, encoding and line endings, and persist a new local ID before reporting success. Say “Imported a copy. The original stays unchanged.” Cancel returns to the previous screen. Duplicate names keep distinct IDs.
2. **Autosave** checkpoints changed revisions during typing and on navigation and suspension. Keep the last good revision until the next write commits. Never let an older completion mark newer edits saved. Show “Saving…” only for slow writes. On failure, keep the text in memory with “Couldn’t save on device” plus Retry and Export a copy. Never silently discard a failed draft.
3. **Export a copy** encodes a snapshot and presents the system destination picker. New notes default to UTF-8 and LF. If text cannot be encoded, offer a UTF-8 copy or Cancel. Distinguish cancellation from failure. Never report success before the picker completes.
4. **Resume** restores the last durable text, stable ID, mode and position. Clamp stale positions. If the last note is unavailable, return to Notes with a recovery message. Do not promise recovery of keystrokes still pending when the process was killed.
5. **Open** asks the document provider for a file. Preserve its encoding and line endings. Keep permission to update the original in memory for this session. Check the current bytes against the digest captured when the document opened or was last saved. If they differ, refuse the write and offer export. Android providers control how a write is committed, so keep a separate copy of important files.
6. **Backup & Restore** includes Trash. Preview the ZIP before importing. Allocate fresh IDs for each restored note and body. Keep unsaved changes in existing editors and report success only after the local index commits.

## Delivery order

| Stage | Work | Exit check |
| --- | --- | --- |
| 0 · Device proof | Build one native MyGo screen on Android and iOS with the existing editor, picker and a local checkpoint. | Type Vietnamese and Japanese, drag selection handles, rotate with the keyboard up, background and relaunch. Verify the committed draft and exported bytes on both systems. |
| 1 · Writing loop | Notes, New, resume, per-note undo, search, pin, rename, Trash, import/export, save states, system light/dark and accessible navigation. | Complete the tasks below with touch alone. No external file changes from ordinary edits. |
| 2 · Distinctive features | Add ruled Paper Mode first, then Markdown preview and heading navigation in a sheet. Add Replace with a visible match count and single-step undo. Test a wide layout. | Toggle modes without changing source bytes. Paper temporarily hides Markdown rendering and restores it on exit. |
| Later | Evaluate code tools, advanced encodings, more papers, shared files and sync against user demand. | Keep floating windows, desktop menus, drag-out tabs and the desktop updater out of the phone shell. |

### Implementation notes

- Branch at [startup](../internal/app/app.go) into one mobile window with a Notes → document route. Keep [desktop tabs](../internal/app/tabs.go) intact. Separate the mobile controls from [note chrome](../internal/app/note.go). Reuse the editor state and the single-owner guard in [markdown.go](../internal/app/markdown.go). Make unconditional autofocus and focus restoration conditional on editing intent.
- Use the pinned MyGo v1.0.0-beta.11 mobile primitives for routing, sheets and safe areas. Its mobile bottom bar hides during typing, so mount the editing row inside the resized content. Avoid double keyboard padding. Verify touch and composition in the actual editor before adding more controls.
- Give mobile notes their own durable index and bodies. [Desktop session backups](../internal/app/session.go) follow open tabs and can be cleaned up when tabs disappear. Reuse revision ordering, not that lifetime. Keep I/O off the UI thread. Checkpoint continuously, request a flush on suspend and keep only compact navigation state in app restoration data.
- Check the pinned module’s `docs/mobile/README.md` and `docs/mobile/interface.md` for lifecycle and input behavior. Use `Dialog.Open` for temporary imports and `Dialog.SaveCopy` for exports. Avoid the desktop in-place save path for picker results.

## Validation before release

The Notes and tablet screenshots in the README come from the native MyGo tester. The Paper Mode screenshot comes from an Android 13 emulator after closing the app process and reopening the saved note. The emulator also exercised the system keyboard and the Files picker. The [iPhone Simulator test](../scripts/ios-smoke.py) exercises the editor and relaunch flow. Check document providers, sharing and keyboards on physical devices before release.

Run a short observed trial with five writers using their usual keyboard. Aim for at least four to finish each task unaided. Treat any loss of a confirmed save or unintended overwrite as a release blocker.

1. Capture a thought from Notes in one tap, switch apps, then resume at the same line.
2. Find a phrase in an older note, edit it, switch notes, return and undo only that edit.
3. Import a CRLF file, change it, explain where the edit lives and export it under another name. Compare the original and exported bytes. Repeat with an unrepresentable character and a cancelled picker.
4. Delete a pinned note and recover it. Simulate a failed write, retry, then kill the process after “Saved on device” and reopen.
5. Open a writable document, edit it and cancel Save to original. Verify that its bytes are unchanged. Confirm once, verify the new content, then make an external change and confirm again. The external change must survive.
6. Share text into the app while closed and while running. Each share should add one note. Share it back out and compare the text. On iOS, use a signed app and extension with a shared App Group.
7. Export a ZIP with a pinned note, a checklist and a deleted note. Preview and cancel, then restore once. Confirm the original notes and Trash still exist and edits to copies are independent.

Use MyGo Tester for tap, scroll, focus, Back, repeated route changes and narrow layouts. Cover 320, 390 and 768 logical units, landscape, 200% text, both appearances and reduced motion. Check VoiceOver, TalkBack, hardware shortcuts, Vietnamese composition, Japanese conversion, emoji selection, keyboard insets and lifecycle events on real devices. Run desktop tests and MyGo vet after shared Go changes.
