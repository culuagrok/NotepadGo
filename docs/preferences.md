# Preferences

Open **File → Preferences** with **Ctrl+,** or go directly to **File → Keyboard Shortcuts** with **Ctrl+K, Ctrl+S**. Use Command for these combinations on macOS. Both actions are in the command palette. On a sticky note, right-click the top bar and choose **Preferences**.

## Change a setting

Search by label or JSON name. Filter by category or choose **Modified** to review changes. Switches and lists take effect immediately. For text and numbers, press Enter or choose **Apply**. **Reset** restores the selected default.

Normal windows and sticky notes have separate fonts, zoom and Paper styles. Group backgrounds apply to notes without individual overrides. Sticky notes, Paper Mode and live Markdown preview always wrap. The default **Markdown** wrap setting wraps Markdown files in regular editing mode.

Under **Files > Open folders in**, choose **Automatic**, **New window** or **Current window**. Automatic reuses an empty workspace, or adds a [workspace](guide.md#workspaces) to the window. New window gives each folder its own window, and Current window replaces the folder shown. Opening a folder that is already open brings it forward. The JSON key `files.openFoldersIn` accepts `automatic`, `new window` and `current window`.

## Change a shortcut

![Move To Bracket with three editor suggestions and a warning that Ctrl+M already minimizes the window](shortcut-suggestions.png)

1. Search for the command or its current keys. Use **Unbound** to find commands without shortcuts.
2. Choose **Record shortcut** and press the keys. For a chord, choose **Second key** and press the next combination. You can also type a binding like `Ctrl+K Ctrl+D`. Type names such as `Escape` directly when the recorder reserves them.
3. To keep the old binding, choose **Add another**. Otherwise the first binding is replaced, or choose **Replace** by a specific binding.
4. Select **Save shortcut**. If there is a conflict, review the affected commands. **Reassign** removes only the overlapping bindings. **Cancel** leaves the assignments alone. Use **Undo** on the saved notification to reverse the whole change.

Try **Save All**. The Notepad++ suggestion conflicts with **Save As** on Windows, while the VS Code suggestion uses a chord. Suggestions use a local selection of Windows defaults from the [Notepad++ community shortcut list](https://community.notepad-plus-plus.org/topic/24277/how-to-print-shortcuts-list), [Sublime Text community reference](https://docs.sublimetext.io/reference/keyboard_shortcuts_win.html) and [VS Code reference](https://code.visualstudio.com/shortcuts/keyboard-shortcuts-windows.pdf). Commands without a reference match offer free combinations. The app does not inspect other editors or know which keys the operating system reserves.

A window shortcut applies across the window. Editor, Find, replacement, settings panel and background controls can reuse a key when their focus contexts are separate. A single shortcut cannot also start a chord in an overlapping context. Finish a chord within two seconds or press Escape to cancel. Text entry, native dialogs, system shortcuts and widget navigation can take priority. Check the command palette for chord hints that native menus cannot display.

## Edit JSON

**Edit JSON** opens the selected file with read-only defaults on the left and your overrides on the right. The palette also offers **Edit Settings JSON** and **Edit Keyboard Shortcuts JSON**. Choose **Open folder** to edit externally. Both files live under the app's `User` directory. Each has a generated schema file for editors with JSON Schema support.

For example, save the following as `settings.json` to wrap all files and set two-column indentation.

```json
{
  "$schema": "settings.schema.json",
  "version": 1,
  "editor.wordWrap": "on",
  "editor.tabSize": 2
}
```

This `keybindings.json` assigns Swap Case and clears the Word Wrap shortcut.

```json
{
  "$schema": "keybindings.schema.json",
  "version": 1,
  "bindings": [
    { "command": "edit.swapCase", "scope": "editor", "keys": ["CmdOrCtrl+Shift+F6"] },
    { "command": "view.toggleWordWrap", "scope": "window", "keys": [] }
  ]
}
```

Each entry replaces the command's bindings. Each string in `keys` is an alternative. Separate the two strokes of a chord with a space. `CmdOrCtrl` means Command on macOS and Control elsewhere. Use the optional `platform` field for `darwin`, `linux` or `windows`. Platform entries take priority over common entries. The scope is fixed by the command and can be omitted. Delete an override to inherit the default again.

Use UTF-8 JSON without comments or trailing commas. Saving applies valid changes across open windows. Errors appear in Preferences and above the JSON editor. The last valid configuration remains active in memory. Save or close edited configuration tabs before making changes in the GUI.

**More → Restore backup** recovers the previous file when available. **More → Reset this file** removes all overrides in the current file. The app keeps a `.bak` copy before GUI writes and preserves invalid content separately during recovery. Existing preferences are imported on first use. Unsaved documents, tab-specific choices and window positions remain in session storage.
