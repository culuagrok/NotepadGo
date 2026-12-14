# NotepadGo preferences and keyboard shortcuts

Proposed design for Windows, macOS and Linux. A user can change any persistent preference or app-controlled shortcut in a searchable window or in JSON. Both paths use the same defaults, validation and live settings. Existing users keep their current behavior on upgrade.

## What the user sees

Open **Preferences** from the menu or command palette. Propose **Ctrl+,** on Windows/Linux and **Cmd+,** on macOS. Provide a menu entry in sticky notes, too, so users can recover even if they remove every shortcut.

| View | What the user can do |
| --- | --- |
| Settings | Search names, descriptions and JSON keys. Browse by category, filter to modified values, see the default and effective value, change a control or reset it. |
| Keyboard Shortcuts | Search by command name, ID or pressed keys. See the scope, every binding and its source. Filter by modified, unbound or conflicting commands. Record a shortcut or chord, add another, replace, remove or reset. |
| Edit JSON | Open read-only defaults beside the editable user file, positioned at the selected setting or command. Offer this action in both views and directly in the palette. |

For example, search for **Swap Case**, record **Ctrl+K, Ctrl+S**, and save. The palette shows the chord and it works in every editor window. If a binding is taken, name the other command and its scope. Offer **Reassign** or **Cancel**. Reassign updates both commands in one write. Reset previews any conflicts before applying.

## File contract

Use `PathUserData/User/settings.json` and `PathUserData/User/keybindings.json`. Generate the read-only defaults from the same definitions the app uses. Ship strict UTF-8 JSON with a version field, descriptions in the defaults viewer, and generated JSON schemas for completion and validation. Store only user overrides so new defaults arrive on upgrade.

Example `settings.json`

```json
{
  "version": 1,
  "appearance.theme": "midnight",
  "editor.wordWrap": "markdown",
  "editor.tabSize": 2,
  "sticky.fontSize": 18
}
```

Example `keybindings.json`

```json
{
  "version": 1,
  "bindings": [
    { "command": "edit.swapCase", "scope": "editor", "keys": ["CmdOrCtrl+K CmdOrCtrl+S"] },
    { "command": "file.save", "scope": "window", "keys": ["CmdOrCtrl+S", "F6"] },
    { "command": "view.toggleWordWrap", "scope": "window", "keys": [] }
  ]
}
```

- Each entry replaces all bindings for one command in one scope. Each string is an alternative. A space separates the two strokes of a chord. An empty array unbinds the command. Deleting an entry or setting restores the default.
- Use `CmdOrCtrl` for a portable primary modifier. Allow explicit platform modifiers and an optional `platform` field with `windows`, `darwin` or `linux`. Apply platform overrides after common overrides. Preserve entries for other platforms during GUI edits.
- Reject duplicate keys, duplicate overrides, invalid values, unknown IDs, unsupported versions and ambiguous bindings. Report the file, location, offending value and suggested fix. Keep the last valid configuration for that file. On first launch with a broken file, use defaults and offer **Open File** and **Restore Backup**. Never silently rewrite invalid files.

## Implementation order

### 1. Inventory current behavior and prove live rebinding

Capture effective shortcuts per OS from native menus in `app.go`, `findpanel.go` and `sticky.go`, window shortcuts in `palette.go` and `tabs.go`, conversions, panel handlers, `selectionBindings` and MyGo's `editor.DefaultBindings()`. Include commands with no binding, such as the actions in `edit_commands.go`. Classify any OS-owned shortcuts or fixed widget interactions explicitly and show limitations in the GUI.

Prototype rebinding Save, Find All, Swap Case and Quick Skip Next in two open windows. Verify native menu precedence, suppression of old editor defaults and recording without executing commands. Test **Ctrl+0** for zoom reset versus **Ctrl+K, Ctrl+0** for Fold All. Resolve native interception before building the full UI.

### 2. Create shared definitions and storage

- Give commands stable IDs, labels, categories, aliases, allowed scopes, availability checks, default bindings and handlers. Resolve the active window and note at invocation. Replace palette indexes as public identities and migrate recent command titles to IDs where unambiguous.
- Define each setting once with its key, type, default, range or choices, category, description and application behavior. Use those definitions for controls, validation, schemas and default files. Keep parsing, merging and conflict checks independent of MyGo views.
- Load defaults and user files before restoring windows. Serialize writes, replace files atomically, retain a backup and watch the directory for external saves and renames. Debounce changes, ignore self-writes and publish validated updates on the UI thread. Keep buffers, selections, scroll position and undo history intact.
- If the JSON tab has unsaved edits, offer to save or return to it before a GUI write. Check the disk revision before replacing a file. On a concurrent external edit, offer reload or review. Never discard either version silently.

### 3. Move preferences out of session recovery

| Destination | Contents |
| --- | --- |
| User settings | Theme, normal and sticky fonts and zoom, Paper styles, group backgrounds, wrap, outline visibility and width, new note mode, and other persistent preferences identified in the inventory. |
| Session and backups | Open tabs, unsaved text, recent commands, window geometry, pin and color state, per-tab preview, Paper mode, background overrides, encoding and line endings. |

Import legacy preferences from `theme.txt` and `Session/session.json` once, preserving explicit user JSON values. Reuse existing normalization in `session.go`, including older sticky and background formats. Back up legacy data and mark migration complete only after a successful write. A reset must never reimport old values. If migration fails, retain legacy preferences and retry safely without blocking document recovery.

Route existing menus, zoom controls and panels through the same settings service. Preserve Markdown-only wrapping as the default and explain temporary overrides such as Paper Mode forcing wrap. Extend coverage to tab size, indentation, whitespace, guides, line numbers, auto-closing pairs, cursor style and scrolling. Make tab conversion in `transform.go` honor explicit tab size while preserving today's four-column default.

### 4. Route shortcuts through one resolved keymap

Resolve the focused panel first, then the editor when focused, then the window. Support Find, palette, Quick Open, sticky and background controls where applicable. Allow reuse in mutually exclusive scopes. Flag collisions and single keys that also start chords in overlapping scopes. Protect normal typing, IME composition and modal input. Cancel pending chords on Escape, timeout, focus loss or keymap reload.

Use MyGo's `ui.ParseKeyShortcut`, `editor.State.Bindings` and `editor.NoCommand` for parsing and replacing built-ins. Replace the special `chordK` handling in `multicursor.go` with general chord handling. Use `MenuItem.SetAccelerator` only for bindings safe for native dispatch. Route context-sensitive bindings through the focused view. Refresh menu labels, palette hints and scoped handlers together. One keypress must execute exactly once.

### 5. Build the two views and verify coverage

Use MyGo controls generated from setting definitions. Start with `ui.ShortcutRecorder` for supported strokes. Add a second stroke for chords and a key picker for keys the recorder reserves, such as Escape. Include **Open User Folder**, **Reload Preferences** and **Reset to Defaults** with a backup and confirmation for bulk reset.

## Release checks

- Compare the default map with the inventory on all three platforms. Require every user preference and bindable command to appear in the GUI and generated defaults. Document any native exceptions.
- Test JSON round trips, migration twice, reset after migration, invalid files, interrupted writes, external changes and edits from two windows.
- Exercise GUI → JSON → restart and JSON → GUI → reset. Verify sticky and normal windows, Find focus, native Edit roles, chord cancellation, remapping and unbinding. Check that old shortcuts stop working and undo history survives.
- Run MyGo UI tests, `go tool mygo vet .` and `CGO_ENABLED=0 go test ./...`. Verify native menu dispatch and keyboard layouts on Windows, macOS and Linux.

The first working milestone is a complete round trip for **Word Wrap** and **Swap Case** through both views and both JSON files. Expand to the full inventory once live reload, conflicts, migration and reset work end to end.
