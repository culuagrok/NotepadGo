# NotepadGo guide

[Overview](../README.md) · [Download](#download) · [Features](#features) · [Shortcuts](#default-shortcuts) · [Build from source](#build-from-source)

## Download

Get the latest version from the [Releases page](https://github.com/culuagrok/NotepadGo/releases/latest).

| System | Download |
| --- | --- |
| Windows | `NotepadGo-<version>-windows-amd64-portable.zip` (unzip and run `NotepadGo.exe`, no install needed) |
| macOS | `NotepadGo-<version>-macos-universal-portable.zip` (Intel and Apple silicon) |
| Linux | `.deb`, `.rpm`, or `NotepadGo-<version>-linux-<amd64\|arm64>-portable.zip` |

NotepadGo updates itself. It checks for a new version in the background and asks before installing. You can also check from **Help > Check for Updates**.

## Features

![A Hội An itinerary in Markdown with an outline, table, Mermaid mind map and checklist beside three colored sticky notes](features.png)

### Simple editing
- **Tabs.** Every open file gets a tab, and each tab has its own undo history.
- **Multiple selections**, as in Sublime Text: Ctrl+D adds the next match, Alt+click adds a caret, Alt+Shift+drag selects a column.
- **Word wrap** (Alt+Z) and **zoom** (Ctrl + mouse wheel, Ctrl+= / Ctrl+-).
- **Syntax highlighting** for about 40 formats, including JSON, YAML, HTML, Go, Markdown, PowerShell, Batch, INI and AutoHotkey.
- **Alternate line colors** (**View > Alternate Line Colors**) tint every other line so long rows, logs and CSV data are easier to follow. Choose the colors in Preferences under **Odd line color** and **Even line color**: `auto` for a light tint of the theme's accent color (distinct from the gray active-line highlight), a hex color such as `#80808018` (the last two digits set opacity), or blank for none.
- **Markdown live preview** (Ctrl+Shift+V) renders tables, pictures, checkboxes, Mermaid diagrams (drawn by [Pele](https://pele.run)) and LaTeX math (`$x^2$`, `\(…\)`, and `$$…$$` or `\[…\]` blocks, drawn by [RaTeX](https://github.com/erweixin/RaTeX) on Windows and by [MathJax](https://www.mathjax.org) elsewhere) in place, with no browser or network. Move the caret to a line to edit its Markdown. Use the **Outline** (Ctrl+Shift+O) to jump between headings.
- **[Subscription tracker](subscriptions.md)** shows upcoming renewals and monthly and yearly costs by currency in a Markdown note. Run **Insert Subscription Tracker** from the command palette to start. Use the bell for optional renewal and trial reminders. The chart shows spending by service and a 12-month forecast.
- **[Peak hours](peak-hours.md)** shows the current rate, a compact timeline and when the rate changes, in your local time, for schedules written in UTC or any fixed offset such as UTC+8. Run **Insert Peak Hours** to add an editable weekday schedule to a Markdown file or sticky note.
- **[Account tracker](accounts.md)** shows when accounts that close after days without a sign-in expire, sorted by days left. Run **Insert Account Tracker**, then use **Mark accessed today** after you sign in. Use the bell for reminders before an account expires.
- **[Task tracker](tasks.md)** is a to-do list with due dates, times, repeats and the time left for each task. Run **Insert Task Tracker**, check tasks off with their circle, and use the bell for alerts when tasks are due.
- **[Kanban board](kanban.md)** keeps cards in lanes such as To do, Doing and Done. Run **Insert Kanban Board**, then drag cards between lanes; each move rewrites the card's row in the Markdown table. Name your own lanes in the marker, and use the bell for alerts when cards are due.
- **Countdowns to the minute**: add a time after any tracker date, such as `2026-12-18 11:00`, and the badge counts down in days and hours, such as **2d 20h left**. The reminder on the day comes at that time.
  [![Task, account and subscription trackers with times in their dates, counting down “in 2d 20h”, “2d 20h left” and “In 2d 20h”](timed-countdowns.png)](timed-countdowns.png)
- **Encodings and line endings**: detected when a file opens, and changeable from the File menu.

### Folders and Explorer

Choose **File > Open Folder…**, or drop a folder on the window, to browse it in **Explorer** beside your tabs. Press **Ctrl+B** (View > Explorer) to hide or show it; with no folder open, Ctrl+B asks for one. **File > Close Folder** closes the folder and leaves your tabs open.

By default, **Automatic** reuses a workspace with a single blank tab and no folder. If you already have a file, a draft, several tabs or another folder open, the folder opens in a new [workspace](#workspaces) of the same window. Change this under **Preferences > Files > Open folders in** by choosing **New window** (a window per folder) or **Current window** (replace the folder of the workspace shown). All three options bring an already open folder to the front. Files dropped together with a folder open alongside it, unless another open folder holds them.

- Explorer follows the tab you are in: it expands the folders around that file, selects it and scrolls to it. The selection clears for a file outside the folder or an untitled tab. A folder you collapse stays collapsed until you switch tabs or show Explorer again.
- Click a file to open it in a tab. A file that is open already, in any window, comes to the front with its unsaved changes. Click a folder to expand it, and drag the edge of Explorer to change its width.
- With the keyboard, use ↑ and ↓ to move, → and ← to expand and collapse, Enter to open, and Esc to go back to the editor. Letters go to the next name that starts with them.
- Right-click a file or folder for **New File…**, **New Folder…**, **Rename…**, **Copy Path**, showing it in the system's file manager, and moving it to the Recycle Bin or Trash. Right-click the empty space for the folder itself.
- Explorer lists hidden files too. It reads folders as you expand them and does not watch them: use the refresh button after another program changes files. Links and junctions to folders are listed but not expanded.
- Each workspace has its own folder, and the next launch brings it back. In a window too narrow for both, Explorer makes way for the editor until there is room.

**Safety limits.** Creating and renaming never replace a file or folder of the same name. An item can't be renamed or trashed while it, or anything inside it, is open in a tab or is the folder of another workspace or window: close that first. Moving to the Recycle Bin or Trash always asks, and when the system can't do it, the item stays where it is. NotepadGo never deletes it permanently instead.

### Workspaces

A window can hold several workspaces, each with its own tabs, folder, Explorer and search. Once there are two, a bar at the left has a button for each: the initials and name of its folder, or **Drafts** for one without a folder. A dot marks unsaved changes.

- Open another folder, or choose **File > New Workspace**, to add one. The **+** under the buttons does both.
- A file opens in the workspace whose folder contains it, in any window, whether you open it from NotepadGo or from the system. If several do, the innermost folder gets it, unless the workspace you are in contains it too. Other files open in the workspace you are in. A file opened from a sticky note's own **Open** stays with the notes.
- Click a button to switch, or press **Ctrl+Alt+PageDown** and **Ctrl+Alt+PageUp** for the next and previous one. Tabs, unsaved text and carets stay as you left them.
- Drag a button onto another to change the order, out of the window to give the workspace a window of its own, or onto another NotepadGo window to move it there.
- **View > Merge All Windows** moves the workspaces of every other window into the one you are in. Windows that hold nothing close, and sticky notes stay. A window that shows a dialog, or is still saving, is left alone: answer it, then merge again.
- Right-click a button for **Move to New Window** and **Close Workspace** (a middle click closes it too). Closing asks to save unsaved changes and leaves the files on disk alone.
- Closing one of several windows closes all its workspaces. Closing the last one, or quitting, keeps them for the next launch.
- Quick Open and Search All Notes list what every workspace has open, and switch to the right one.

### Command palette and Quick Open

Press **Ctrl+Shift+P** to see the last three commands you ran from the palette, most recent first. Press **Enter** to repeat the first one, use ↑ and ↓ to choose another, or start typing to search all commands. Esc closes the palette. On macOS use Command in place of Ctrl.

| Command Palette · Ctrl+Shift+P | Quick Open · Ctrl+P |
| --- | --- |
| [![Three recently used commands at the top of the command palette](commands.png)](commands.png) | [![Quick Open finding files containing “film” across two windows](quick-open.png)](quick-open.png) |

- Search **Selection** for multi-cursor actions or **Window** to manage windows. macOS also keeps its native Window menu.
- **Change Font** searches installed font families. Type `mono` to find monospaced fonts. In Paper Mode it changes the handwriting font, leaving the regular editor font intact. **Reset Font** restores the default for the active mode. Normal windows and sticky notes remember separate fonts and zoom levels across restarts.
- **Ctrl+P** searches filenames and paths across open windows, recent files, and the folder open in Explorer with its subfolders, even while Explorer is hidden. With no folder open, it looks in the current file's folder instead. Type a few letters in order, such as `rme` for `README.md`. Selecting an open document switches to its tab. The folder search skips dot folders, `node_modules` and symlinks, and stops at 10,000 results. It does not search a whole drive such as `C:\`: open a folder in it.
- Try **Sort Lines**, **Unique Lines**, **Uppercase**, **Snake Case**, **Trim Trailing Whitespace**, **Tabs → Spaces** or **Spaces → Tabs**. Tab conversion uses four-column stops.
- Search **Height**, **Alphabetic**, **Katakana** or **Hiragana** for width and kana conversions. For example, **Full Height → Half Height** changes `Ａ１ ひらがな` to `A1 ﾋﾗｶﾞﾅ`, and **Half Height Katakana → Full Katakana** changes `ｶﾞ` to `ガ`. Width, kana and tab conversions act on each selection, or the whole document when nothing is selected. Ctrl+Z undoes the changes together.

### Background images

Open **View > Background…** or search for **Background** with Ctrl+Shift+P. On a sticky note, open the color menu or right-click the top bar and choose **Background…**. In Paper Mode, the same controls appear in Paper settings.

Choose **Add background…** and select a PNG, JPEG, GIF (first frame) or SVG. The session remembers the image path, so keep the original file in place.

- **Repeat pattern** fills the page with copies of a small picture. **Original size** keeps each tile the same size as the window changes. For example, a 12 × 8 image repeats every 12 × 8 logical pixels at 100% **Tile size**, or every 24 × 16 at 200%. Choose **Page size** to scale tiles with the window. Turn repeat off to return to your single picture.
- **Placement** centers the picture or pins it to one of four corners. A pinned picture stays in its corner as the window resizes. Use **Image size** and **Opacity** to keep the writing legible.
- **Move** lets you drag the picture or fine-tune its position with the arrow keys. Click **Done** or press **Esc** to finish.
- Changes start on **this note only**. **Apply to all** replaces individual choices in the named group and sets the default for new notes in that group. **Use group background** restores the shared choice. **Remove** hides the picture on this note first.

Normal notes, sticky notes and Paper Mode have separate backgrounds. Paper Mode takes precedence in either window type. Leave it to see the note's previous background again.

### Paper Mode

Press **Ctrl+Alt+P** (View > Paper Mode) to turn the current tab into a notebook. For a Vietnamese school exercise book, choose **4 ô ly**, **Purple** ink and **Dancing Script**. You can also try ruled, dashed, handwriting practice, 5 ô ly, Seyès, grid, dotted or blank paper. Adjust the paper color, ink, font size, line spacing, ruling strength and red margin as you type.

![Lines from Nguyễn Du’s Truyện Kiều in purple Dancing Script on 4 ô ly paper, with Thúy Kiều and Thúy Vân beside the verse and the background controls open](paper-mode.png)

To try the example, save the [Thúy Kiều and Thúy Vân illustration](truyen-kieu.png) and choose it as your background. The example uses 85% opacity and 15% line strength.

Close the panel with **×** to keep writing. Click **Paper** in the status bar or run **Paper Settings** from Ctrl+Shift+P to reopen it. The session remembers which tabs use paper. Normal windows share one set of paper settings and sticky notes share another. Paper Mode temporarily hides Markdown formatting, the outline and line numbers. Press Ctrl+Alt+P again to return to the regular editor. Your files stay plain text.

The app bundles [Patrick Hand](../internal/app/fonts/PatrickHand-OFL.txt) and [Dancing Script](../internal/app/fonts/DancingScript-OFL.txt) under the SIL Open Font License. Use **…** beside the font selector to browse installed fonts.

### Japanese encodings and binary decoding

Search **SJIS** in the palette or use the shortcuts below. The editor displays Unicode. When the source needs decoding, the command processes the selected text or the entire document. The target encoding applies to the **whole file** on the next save. Check the status bar and use **Save As** to keep the original. Automatic detection can confuse EUC-JP and Shift_JIS, so choose the source explicitly if you know it.

| Convert to Shift_JIS | Shortcut | Convert from Shift_JIS | Shortcut |
| --- | --- | --- | --- |
| Automatic | Alt+F12 | | |
| E-Mail (JIS, including MIME headers) | Alt+F11 | JIS (ISO-2022-JP) | Shift+Alt+F11 |
| EUC-JP | Alt+F10 | EUC-JP | Shift+Alt+F10 |
| UTF-16 LE | Alt+F9 | | |
| UTF-16 BE | Palette only | | |
| UTF-8 | Alt+F8 | UTF-8 | Shift+Alt+F8 |
| UTF-7 | Alt+F7 | UTF-7 | Shift+Alt+F7 |

**Base64 Decode and Save** (Alt+F6) and **uudecode and Save** (Alt+F5) decode the selection or whole document and ask where to save the resulting bytes. The source text stays unchanged.

### Search and replace

![Regex search matching six photo IDs in a CSV file and keeping their numbers in the replacement](search.png)

- A find panel at the bottom of the window (Ctrl+F) with **regex**, **match case**, **whole word** and **in selection**, and a live match count.
- **Replace** (Ctrl+H) and **Replace All** in a single undo step. Regex replacements accept `\1` or `$1` for groups.
- **Find All** (Alt+Enter) selects every match, so typing edits all of them at once.
- **Search All Notes** (Ctrl+Shift+F) looks through every open tab, sticky note and window at once, unsaved notes included, then through recent files and the folder open in Explorer, or the current file's folder when none is, with subfolders. Matches are grouped by document with their line. Use ↑ and ↓ to choose one and Enter to jump to it, then F3 for the next match in that document. Select a word first to search for it. Turn off **Files** (Alt+F) to search only what is open; regex (Alt+R), match case (Alt+C) and whole word (Alt+W) work here too. The file search skips what Quick Open skips, files over 4 MB, files that aren't text and OneDrive files that aren't downloaded.

### Windows and sessions
- **Reopen Closed Tab** (Ctrl+Shift+T) brings back the last tab you closed, where it was, with its undo history and any changes you chose not to save. Press it again for the one before, up to 20. Sticky notes come back as sticky notes. Closed tabs are kept in memory only, so quitting forgets them.
- **Session snapshot**, as in Notepad++: quitting never asks you to save. The next launch reopens your tabs, unsaved text included. If the computer stops in the middle of a save, or the list of tabs is damaged, the next launch brings the unsaved text back and tells you what it recovered.
- When another app edits the same file, NotepadGo merges changes on separate lines. If the same lines changed, choose **Merge** to review the conflicts, **Keep Mine**, **Save As** or **Revert**.
- Drag files onto the window to open them, or a folder to browse it in Explorer. Drag a tab out of the window to give it its own window.
- Light and dark themes that follow the system, or switch them with Ctrl+Shift+D. View > Theme also has Paper (warm, yellowed paper like an old book) and Mint, and three dark ones: Gray, Midnight and Coffee. Your choice is kept for the next launch.
- Sticky notes: right-click a tab and choose Open as Sticky Note, or press Ctrl+Alt+N (View > Sticky Note), and the document becomes a small note with no title bar, menu bar, tabs or status bar, only a slim bar you drag it by. Give each note its own color (yellow, green, pink, purple, blue, orange, charcoal, or the theme's) with the drop button or a right-click on its bar. Click the pin to keep it on top of other windows (it turns red; Ctrl+Alt+T or View > Always on Top too). Ctrl+Alt+N on a window with several tabs makes only the tab shown a note. Ctrl+N in a note makes another note; a file opened from a note asks whether to open it in a new sticky note or in place of the note's document, Alt shows the menus, and the window button (or Ctrl+Alt+N again) puts it back among the tabs of your window, or turns it into a window when you have none. Notes come back, pinned or not, at the next launch.

## Preferences and keyboard shortcuts

Use **File > Preferences** (Ctrl+,) to search settings or **File > Keyboard Shortcuts** (Ctrl+K, Ctrl+S) to record a shortcut or chord. See suggestions from Notepad++, Sublime Text and VS Code, review conflicts before reassigning, or choose **Edit JSON** for side-by-side defaults and user overrides. [Preferences guide](preferences.md)

### Default shortcuts

| Action | Shortcut |
| --- | --- |
| Command Palette | Ctrl+Shift+P |
| Quick Open | Ctrl+P |
| Show / hide Explorer | Ctrl+B |
| New tab / Close tab | Ctrl+N / Ctrl+W |
| Reopen closed tab | Ctrl+Shift+T |
| Save / Save all | Ctrl+S / Ctrl+Alt+S |
| Next / Previous tab | Ctrl+Tab / Ctrl+Shift+Tab |
| Next / Previous workspace | Ctrl+Alt+PageDown / Ctrl+Alt+PageUp |
| Find / Find next / Find previous | Ctrl+F / F3 / Shift+F3 |
| Replace | Ctrl+H |
| Find all (select every match) | Alt+Enter |
| Go to line | Ctrl+G |
| Search all notes | Ctrl+Shift+F |
| Add next match to selection | Ctrl+D |
| Split selection into lines | Ctrl+Shift+L |
| Minimize window | Ctrl+M |
| Toggle Paper Mode | Ctrl+Alt+P |
| Word wrap | Alt+Z |
| Zoom in / out / reset | Ctrl+= / Ctrl+- / Ctrl+0 |
| Markdown live preview | Ctrl+Shift+V |
| Markdown outline | Ctrl+Shift+O |
| Toggle light / dark | Ctrl+Shift+D |
| Sticky note on / off | Ctrl+Alt+N |
| Always on top | Ctrl+Alt+T |

On macOS, use Cmd instead of Ctrl.

## Build from source

NotepadGo is written in Go with [MyGo](https://github.com/egoist/mygo)'s native UI. You need the Go version listed in `go.mod`.

```sh
git clone https://github.com/culuagrok/NotepadGo.git
cd NotepadGo
go build .                 # a quick build for this machine
go tool mygo build         # the app as it is released, in build/
.\scripts\build-test.ps1     # "NotepadGo Test", in build-test/: its own settings and session, runs beside NotepadGo
CGO_ENABLED=0 go test ./...
```

To regenerate the screenshots from the app's UI, set `NOTEPAD_DOCS` to the absolute path of the `docs` directory and run `go test -count=1 ./internal/app -run '^TestReadmeScreenshots$'`.

See [CHANGELOG.md](../CHANGELOG.md) for what changed in each version.
