# NotepadGo

![NotepadGo showing a JSON file in the Midnight theme alongside handwritten field notes on ruled paper](docs/screenshot.png)

NotepadGo is a minimalist text editor for **Windows, macOS and Linux**. Edit code, write Markdown or turn a plain text file into a handwritten notebook. Pin a note beside your work and pick up where you left off the next time you open the app.

## Mobile preview

| Notes | Paper Mode on Android | Tablet layout |
| --- | --- | --- |
| [![Pinned and recent notes](docs/mobile-notes.png)](docs/mobile-notes.png) | [![A restored handwritten note](docs/mobile-android.png)](docs/mobile-android.png) | [![Notes and editor side by side](docs/mobile-tablet.png)](docs/mobile-tablet.png) |

The native phone and tablet UI is in preview for Android and iOS. Tap **New note** to start typing. **Done** hides the keyboard and reveals Find, Paper and New note. Return to **Notes** to search titles and text. On wider screens the list stays beside the editor.

Notes save in the app’s private storage. **More** offers pinning, renaming, Markdown preview, headings and Trash. Restore deleted notes from the Trash button in Notes.

On the **beta.2 test branch**, you can also do the following.

- **Open** a text file up to 4 MiB from Notes or your file manager. Autosave keeps a local copy. To update a writable file, choose **More → Save to original** and confirm. Reopen the file after restarting the app or if the provider revokes access. If the original changed, use **Export a copy** to preserve both versions. **Import** always creates an independent copy.
- **Share text** from More. You can also share text into NotepadGo from another app. On iOS this requires the signed Share Extension described below. Shared text appears when you return to Notes.
- **Backup & Restore** in the Notes header exports an unencrypted ZIP including Trash. Keep it private. Review the preview before choosing **Restore copies**. Restoring adds new copies every time. It leaves existing notes untouched. The limits are 5,000 notes, 8 MiB per note and 64 MiB total including the manifest.
- **Checklist** above the keyboard inserts a Markdown task. Tap the box to check it off. Return continues a list and Return on an empty task ends it. Swipe the formatting row for links, indentation and other tools. For large files over 256 KiB, edit the Markdown source directly.

Find published previews on the [Releases page](https://github.com/culuagrok/NotepadGo/releases). Builds on `test/mobile-beta2` are [Actions artifacts](https://github.com/culuagrok/NotepadGo/actions/workflows/mobile-beta.yml?query=branch%3Atest%2Fmobile-beta2) for seven days. They do not publish a release. Use the compressed ARM64 APK for compatible Android phones. The AAB retains ARM64, ARMv7 and x86-64 for store distribution. A temporary debug key can change between builds. **Export your notes before uninstalling an older version.** On beta.1, export each important note separately.

The device IPA is unsigned. Provision and sign both the host (`com.culuagrok.notepadgo`) and the embedded Share Extension (`com.culuagrok.notepadgo.share`) for your device. Both signing profiles and signed entitlements need the App Group `group.com.culuagrok.notepadgo` to receive shared text. If changing identifiers, also update the group in both Swift sources. Sign the extension before signing the host.

Build with the Android SDK, JDK and NDK, or with Xcode on macOS for iOS. The Android build uses a debug signing key unless you configure a release keystore. iOS device builds require signing.

```sh
go tool mygo build -platform android
go tool mygo build -platform ios/simulator
go tool mygo build -platform ios
```

See the [mobile UX plan and test scenarios](docs/mobile-ux.md). The desktop release packages below use the existing tabbed editor.

For an iOS device build with inbound sharing, first run `python3 scripts/build-ios-share.py 1.1.0 2` on macOS and add `{"path":"build/Share.appex"}` to the `ios.extensions` array in `mygo.json`. Match the host version and build number. The [mobile workflow](.github/workflows/mobile-beta.yml) does this automatically. For a stable Android signing key on release branches, configure the Actions secrets `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEY_ALIAS`, `ANDROID_KEYSTORE_PASSWORD` and `ANDROID_KEY_PASSWORD`. Test branches always use the debug key.

For maintainers, pushing a branch named `release/v1.1.0-beta.1` (using a new beta number for each release) starts the mobile builds and iPhone simulator test. GitHub Actions publishes a prerelease at that commit only after all checks pass. The simulator screenshots are available in the workflow run for seven days. Push `test/ios-simulator` to run only the simulator test.

## Download

Get the latest version from the [Releases page](https://github.com/culuagrok/NotepadGo/releases/latest).

| System | Download |
| --- | --- |
| Windows | `NotepadGo-<version>-windows-amd64-portable.zip` (unzip and run `NotepadGo.exe`, no install needed) |
| macOS | `NotepadGo-<version>-macos-universal-portable.zip` (Intel and Apple silicon) |
| Linux | `.deb`, `.rpm`, or `NotepadGo-<version>-linux-<amd64\|arm64>-portable.zip` |

NotepadGo updates itself. It checks for a new version in the background and asks before installing. You can also check from **Help > Check for Updates**.

## Features

![A Hội An itinerary in Markdown with an outline, table, Mermaid mind map and checklist beside three colored sticky notes](docs/features.png)

### Simple editing
- **Tabs.** Every open file gets a tab, and each tab has its own undo history.
- **Multiple selections**, as in Sublime Text: Ctrl+D adds the next match, Alt+click adds a caret, Alt+Shift+drag selects a column.
- **Word wrap** (Alt+Z) and **zoom** (Ctrl + mouse wheel, Ctrl+= / Ctrl+-).
- **Syntax highlighting** for about 40 formats, including JSON, YAML, HTML, Go and Markdown.
- **Markdown live preview** (Ctrl+Shift+V) renders tables, pictures, checkboxes and Mermaid diagrams (drawn by [Pele](https://pele.run)) in place. Move the caret to a line to edit its Markdown. Use the **Outline** (Ctrl+Shift+O) to jump between headings.
- **Encodings and line endings**: detected when a file opens, and changeable from the File menu.

### Command palette and Quick Open

Press **Ctrl+Shift+P** to see the last three commands you ran from the palette, most recent first. Press **Enter** to repeat the first one, use ↑ and ↓ to choose another, or start typing to search all commands. Esc closes the palette. On macOS use Command in place of Ctrl.

| Command Palette · Ctrl+Shift+P | Quick Open · Ctrl+P |
| --- | --- |
| [![Three recently used commands at the top of the command palette](docs/commands.png)](docs/commands.png) | [![Quick Open finding files containing “film” across two windows](docs/quick-open.png)](docs/quick-open.png) |

- Search **Selection** for multi-cursor actions or **Window** to manage windows. macOS also keeps its native Window menu.
- **Change Font** searches installed font families. Type `mono` to find monospaced fonts. In Paper Mode it changes the handwriting font, leaving the regular editor font intact. **Reset Font** restores the default for the active mode. Normal windows and sticky notes remember separate fonts and zoom levels across restarts.
- **Ctrl+P** searches filenames and paths across open windows, recent files, and the current file's folder and subfolders. Type a few letters in order, such as `rme` for `README.md`. Selecting an open document switches to its tab. The folder search skips dot folders, `node_modules`, symlinks and volume roots, and stops at 10,000 results.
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

Press **Ctrl+Alt+P** to turn the current tab into a notebook. For a Vietnamese school exercise book, choose **4 ô ly**, **Purple** ink and **Dancing Script**. You can also try ruled, dashed, handwriting practice, 5 ô ly, Seyès, grid, dotted or blank paper. Adjust the paper color, ink, font size, line spacing, ruling strength and red margin as you type.

![Lines from Nguyễn Du’s Truyện Kiều in purple Dancing Script on 4 ô ly paper, with Thúy Kiều and Thúy Vân beside the verse and the background controls open](docs/paper-mode.png)

To try the example, save the [Thúy Kiều and Thúy Vân illustration](docs/truyen-kieu.png) and choose it as your background. The example uses 85% opacity and 15% line strength.

Close the panel with **×** to keep writing. Click **Paper** in the status bar or run **Paper Settings** from Ctrl+Shift+P to reopen it. The session remembers which tabs use paper. Normal windows share one set of paper settings and sticky notes share another. Paper Mode temporarily hides Markdown formatting, the outline and line numbers. Press Ctrl+Alt+P again to return to the regular editor. Your files stay plain text.

The app bundles [Patrick Hand](internal/app/fonts/PatrickHand-OFL.txt) and [Dancing Script](internal/app/fonts/DancingScript-OFL.txt) under the SIL Open Font License. Use **…** beside the font selector to browse installed fonts.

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

![Regex search matching six photo IDs in a CSV file and keeping their numbers in the replacement](docs/search.png)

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
| Command Palette | Ctrl+Shift+P |
| Quick Open | Ctrl+P |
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

To regenerate the six screenshots from the app's UI, set `NOTEPAD_DOCS` to the absolute path of the `docs` directory and run `go test -count=1 ./internal/app -run '^TestReadmeScreenshots$'`.

See [CHANGELOG.md](CHANGELOG.md) for what changed in each version.
