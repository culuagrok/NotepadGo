# NotepadGo

**A simple notepad. Nothing in your way.**

NotepadGo is a minimalist text editor for Windows, macOS and Linux. Open a file, edit it, search it, replace in it, and get on with your day. It is small, starts quickly, and stays fast: only what changes on screen is redrawn, so typing stays instant even in big files.

![NotepadGo in light and dark mode, searching for "Ctrl" with every match selected](docs/screenshot.png)

## Download

Get the latest version from the [Releases page](https://github.com/culuagrok/NotepadGo/releases/latest).

| System | Download |
| --- | --- |
| Windows | `NotepadGo-<version>-windows-amd64-portable.zip` (unzip and run `NotepadGo.exe`, no install needed) |
| macOS | `NotepadGo-<version>-macos-universal-portable.zip` (Intel and Apple silicon) |
| Linux | `.deb`, `.rpm`, or `NotepadGo-<version>-linux-<amd64\|arm64>-portable.zip` |

NotepadGo updates itself. It checks for a new version in the background and asks before installing. You can also check from **Help > Check for Updates**.

## Features

![A Markdown file edited in the live preview, with a task list, a table and a colored Mermaid mind map drawn in place, beside yellow, pink and charcoal sticky notes](docs/features.png)

### Simple editing
- **Tabs.** Every open file gets a tab, and each tab has its own undo history.
- **Multiple selections**, as in Sublime Text: Ctrl+D adds the next match, Alt+click adds a caret, Alt+Shift+drag selects a column.
- **Word wrap** (Alt+Z) and **zoom** (Ctrl + mouse wheel, Ctrl+= / Ctrl+-).
- **Syntax highlighting** for about 40 formats (JSON, YAML, HTML, Go, Markdown and more), plus a **Markdown live preview** (Ctrl+Shift+V), as in Obsidian: the document shows rendered right in the editor and you edit it there, the Markdown of the line you are on showing to edit. Tables, pictures, check boxes and **Mermaid diagrams** (drawn by [Pele](https://pele.run)) show in place.
- **Encodings and line endings**: detected when a file opens, and changeable from the File menu.

### Command palette and Quick Open

Press **Ctrl+Shift+P** and type part of a command name. Use ↑ and ↓ to choose, Enter to run, or Esc to cancel. On macOS use Command in place of Ctrl.

- Search **Selection** for multi-cursor actions or **Window** to manage windows. macOS also keeps its native Window menu.
- **Change Font** searches installed font families. Type `mono` to find monospaced fonts. The choice applies to every window and survives a restart. **Reset Font** restores the editor default.
- **Ctrl+P** searches filenames and paths across open windows, recent files, and the current file's folder and subfolders. Type a few letters in order, such as `rme` for `README.md`. Selecting an open document switches to its tab. The folder search skips dot folders, `node_modules`, symlinks and volume roots, and stops at 10,000 results.
- Try **Sort Lines**, **Unique Lines**, **Uppercase**, **Snake Case**, **Trim Trailing Whitespace**, **Tabs → Spaces** or **Spaces → Tabs**. Tab conversion uses four-column stops.
- Search **Height**, **Alphabetic**, **Katakana** or **Hiragana** for width and kana conversions. For example, **Full Height → Half Height** changes `Ａ１ ひらがな` to `A1 ﾋﾗｶﾞﾅ`, and **Half Height Katakana → Full Katakana** changes `ｶﾞ` to `ガ`. Width, kana and tab conversions act on each selection, or the whole document when nothing is selected. Ctrl+Z undoes the changes together.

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
- A find panel at the bottom of the window (Ctrl+F) with **regex**, **match case**, **whole word** and **in selection**, and a live match count.
- **Replace** (Ctrl+H) and **Replace All** in a single undo step. Regex replacements accept `\1` or `$1` for groups.
- **Find All** (Alt+Enter) selects every match, so typing edits all of them at once.

### Out of your way
- **Session snapshot**, as in Notepad++: quitting never asks you to save. The next launch reopens your tabs, unsaved text included.
- Drag files onto the window to open them. Drag a tab out of the window to give it its own window.
- Light and dark themes that follow the system, or switch them with Ctrl+Shift+D. View > Theme also has Paper (warm, yellowed paper like an old book) and Mint, and three dark ones: Gray, Midnight and Coffee. Your choice is kept for the next launch.
- Sticky notes: right-click a tab and choose Open as Sticky Note, or press Ctrl+Alt+N (View > Sticky Note), and the document becomes a small note with no title bar, menu bar, tabs or status bar, only a slim bar you drag it by. Give each note its own color (yellow, green, pink, purple, blue, orange, charcoal, or the theme's) with the drop button or a right-click on its bar. Click the pin to keep it on top of other windows (it turns red; Ctrl+Alt+T or View > Always on Top too). Ctrl+N in a note makes another note; a file opened from a note asks whether to open it in a new sticky note or in place of the note's document, Alt shows the menus, and the window button turns it back into a window. Notes come back, pinned or not, at the next launch.

## Keyboard shortcuts

| Action | Shortcut |
| --- | --- |
| New tab / Close tab | Ctrl+N / Ctrl+W |
| Save / Save all | Ctrl+S / Ctrl+Alt+S |
| Next / Previous tab | Ctrl+Tab / Ctrl+Shift+Tab |
| Find / Find next / Find previous | Ctrl+F / F3 / Shift+F3 |
| Replace | Ctrl+H |
| Find all (select every match) | Alt+Enter |
| Go to line | Ctrl+G |
| Add next match to selection | Ctrl+D |
| Split selection into lines | Ctrl+Shift+L |
| Minimize window | Ctrl+M |
| Word wrap | Alt+Z |
| Zoom in / out / reset | Ctrl+= / Ctrl+- / Ctrl+0 |
| Markdown live preview | Ctrl+Shift+V |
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

See [CHANGELOG.md](CHANGELOG.md) for what changed in each version.
