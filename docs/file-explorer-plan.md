# Open Folder and File Explorer

Proposed for NotepadGo 1.8 on Windows, macOS and Linux. See the [implementation checklist](file-explorer-tasks.md) for the order of work and release checks.

## What users gain

Open a folder once and keep browsing and searching it while switching tabs. For example, open `Notes`, edit `Notes/Projects/app.md`, then switch to an unsaved tab. **Ctrl+P** should still find `Notes/Archive/ideas.md` and **Ctrl+Shift+F** should still find text inside it. Hiding Explorer keeps that behavior. Closing the folder restores today's search behavior and leaves both tabs open.

## Window behavior

Each normal window can have one folder. A new window starts with Explorer hidden. A folder belongs to its window, so moving a tab between windows leaves both folders unchanged. Use Cmd in place of Ctrl on macOS.

| Action | Result |
| --- | --- |
| **File > Open Folder…** | Focus the window that already has the folder. Otherwise, **Automatic** reuses an empty window and opens a new one if the current window has files, drafts, multiple tabs or a folder. **Preferences > Files > Open folders in** also offers **New window** and **Current window**. Cancel or a failed selection leaves the previous folder intact. |
| Drop a folder | Apply the same rules. Open regular files alongside the first folder in drop order. If more folders were dropped, say which one opened. |
| **View > Explorer** or **Ctrl+B** | Toggle the sidebar. With no folder, show the folder picker. Cancel keeps the sidebar hidden. |
| **File > Close Folder** | Clear the folder, cancel pending reads and hide Explorer. Disable this command when no folder is open. |
| Switch to sticky mode | Hide Explorer and suspend folder commands and the explicit search root. Keep the window's folder for the return to normal mode. Keep existing sticky file drops. |

Expose the three menu commands in the command palette and keyboard shortcut preferences. Preserve **Ctrl+Shift+O** for Markdown Outline. Keep command-line file handling unchanged.

## First milestone · Browse and search

Place a resizable left pane below the tab bar. Keep the existing editor and right-hand Markdown Outline together. Use the app's theme, font scale, icons and focus styles. Start near 240 logical pixels, clamp the width on resize and temporarily hide the pane if the editor would become unusable. Keep the user's chosen width and visibility when space returns.

```text
 README.md    app.md    Untitled    +
┌────────────────────┬───────────────────────┬──────────────┐
│ Notes       ↻   ×  │ # My project          │ Outline      │
│ ▸ Archive          │                       │ My project   │
│ ▾ Projects         │ ## Next steps         │   Next steps │
│     app.md         │                       │              │
│   README.md        │                       │              │
└────────────────────┴───────────────────────┴──────────────┘
```

- Show the folder name with the full path in a tooltip. Label the header buttons **Refresh** and **Hide Explorer**. The latter has the same effect as Ctrl+B.
- List folders before files, sorted by name with a stable tie-breaker. Use distinct folder and file icons. Show hidden entries and dependency folders when browsing so users can reach files such as `.gitignore`. Keep the existing search exclusions.
- Load one directory at a time when expanded. Show loading, empty and error states with a way to retry. Keep links visible but do not traverse directory links or junctions. Refresh reloads expanded directories and preserves selection and expansion where possible. Manual refresh covers external changes in this milestone.
- Click a folder to toggle it. Click a file to open it or focus its existing tab, even in another window. Highlight the active file when visible. Keep keyboard selection distinct from the active file. Up/Down move, Right expands or enters, Left collapses or selects the parent, Enter activates and Escape returns focus to the editor.
- Offer **Copy Path** and **Reveal in File Manager** on the root and entries. Use the platform's file manager name where appropriate.

### Search rules

Use one function in both Quick Open and Search All Notes to choose the directory to scan. Prefer the window's open folder, otherwise the active saved file's parent, otherwise no directory. The folder replaces only the directory part of the search. Keep open tabs across windows, unsaved contents, recent files, deduplication and the **Files** toggle. An open buffer wins over its disk contents.

Preserve existing scan limits and exclusions, including the volume-root guard, hidden directories, `node_modules`, file size and offline-file checks where they apply. If a volume root is opened, allow manual browsing and explain that recursive search is unavailable there. When switching or closing a folder, discard old directory results and invalidate any cached search file list.

### Recovery

Store the folder path, sidebar visibility and preferred width per window in the session. Older sessions open with no folder. Restore tabs independently of directory reads. If a restored folder is missing or inaccessible, show its path and offer **Retry**, **Open Folder…** and **Close Folder**. Keep the chosen root until replaced or closed. Do not silently search a different directory. Leave tree caches and expanded rows out of the session.

## Second milestone · Manage files

Add **New File**, **New Folder**, **Rename** and **Move to Trash** to the context menu. Use **Move to Recycle Bin** on Windows. Offer creation on directories, including the root. Open a newly created file in a tab and reveal newly created entries. Refresh affected directories after each operation.

- Accept a single valid name. Reject empty names, `.`, `..`, separators, absolute paths and platform-invalid names. Use exclusive creation and a rename operation that cannot replace an existing destination. On failure, keep the original entry and show the reason.
- Protect the open root. Before renaming or trashing an entry, check all windows, including sticky notes, for open files at or below it. For this version, block the operation and identify the affected tabs so the user can save and close them first. Also protect other windows' open roots. Check path boundaries and platform case rules.
- Confirm trash actions with the exact path and indicate when a directory includes its contents. Use the system trash API. Report failures and refresh the actual disk state. Never fall back to permanent deletion.

## Later work

Multiple roots in a window, Git badges, live directory watching, drag-to-move, renaming open files and folder arguments at launch can be considered separately. This proposal leaves release numbering and publication to the maintainer.
