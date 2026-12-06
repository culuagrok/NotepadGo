package main

import (
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Multiple selections, as Sublime Text edits with them: Ctrl+D adds the
// next occurrence of the selection, Ctrl+K, Ctrl+D skips it instead,
// Ctrl+Shift+L splits the selections into lines, Ctrl+Alt+Up and Down add
// a caret above and below, Alt+F3 selects every occurrence, Ctrl+U undoes
// the last change of the selections, Alt+click adds a caret and
// Alt+Shift+drag selects a column; Escape goes back to one. The Selection
// menu has them, and the status bar counts the selections.

// selectionBindings are the editor's bindings NotepadGo changes, as
// Sublime Text has them.
var selectionBindings = []editor.Binding{
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyL, Command: editor.SplitSelectionIntoLines},
}

// editorInput sees the input of n's editor before it: the zoom's, and the
// chords of Ctrl+K.
func (n *note) editorInput(ev ui.InputEvent) bool {
	if n.ws != nil && n.ws.zoomInput(ev) {
		return true
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		n.chordK = false
	case ui.InputKeyDown:
		if ev.Key == ui.KeyUnknown {
			return false // a modifier on its own, as Ctrl held for the chord's second key
		}
		if n.chord(ev.Mods, ev.Key) {
			return true
		}
		if ev.Mods == ui.Cmd && ev.Key == ui.KeyK {
			n.chordK = true
			return true
		}
	}
	return false
}

// chord ends a chord begun with Ctrl+K with mods+key, and reports whether
// one was begun: Ctrl+K, Ctrl+D skips an occurrence, and the editor's own
// chords, as Ctrl+K, Ctrl+0 to fold everything, run their commands. A
// menu item whose shortcut ends a chord asks it first, as the menu takes
// the key before the editor.
func (n *note) chord(mods ui.Modifiers, key ui.Key) bool {
	if n == nil || !n.chordK {
		return false
	}
	n.chordK = false
	if mods == ui.Cmd && key == ui.KeyD {
		n.skipNext()
		return true
	}
	for _, b := range editor.DefaultBindings() {
		if b.Mods == ui.Cmd && b.Key == ui.KeyK && b.ThenMods == mods && b.ThenKey == key {
			n.code.Run(b.Command)
			break
		}
	}
	n.ws.redraw()
	return true // a key ending no chord is the chord's, as in the editor
}

// skipNext selects the next occurrence of the newest selection in place
// of it, as Sublime Text's Quick Skip Next: the others stay.
func (n *note) skipNext() {
	st := n.code
	cur := st.Selection()
	if cur.Anchor == cur.Head {
		st.Run(editor.SelectNext) // a caret selects its word first
		return
	}
	before := len(st.Selections())
	if !st.Run(editor.SelectNext) || len(st.Selections()) == before {
		return // no other occurrence
	}
	next := st.Selection()
	sels := slices.DeleteFunc(st.Selections(), func(s editor.Selection) bool { return s == cur || s == next })
	st.SetSelections(append(sels, next)...)
}

// singleSelection keeps the newest selection alone.
func (n *note) singleSelection() {
	n.code.SetSelections(n.code.Selection())
}

// selectionMenu is Sublime Text's Selection menu.
func selectionMenu() *mygo.MenuItem {
	do := func(label, accel string, fn func(n *note)) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accel, Click: func(_ *mygo.MenuItem, win *mygo.Window) {
			if n := noteOf(win); n != nil {
				fn(n)
				n.ws.redraw()
			}
		}}
	}
	run := func(label, accel string, cmd editor.Command) *mygo.MenuItem {
		return do(label, accel, func(n *note) { n.code.Run(cmd) })
	}
	// The second key of a chord of Ctrl+K comes to the menu item of its
	// shortcut.
	chorded := func(label, accel string, key ui.Key, cmd editor.Command) *mygo.MenuItem {
		return do(label, accel, func(n *note) {
			if !n.chord(ui.Cmd, key) {
				n.code.Run(cmd)
			}
		})
	}
	return &mygo.MenuItem{Label: "Selection", Submenu: []*mygo.MenuItem{
		run("Split into Lines", "CmdOrCtrl+Shift+L", editor.SplitSelectionIntoLines),
		run("Add Previous Line", "CmdOrCtrl+Alt+Up", editor.AddCursorAbove),
		run("Add Next Line", "CmdOrCtrl+Alt+Down", editor.AddCursorBelow),
		do("Single Selection", "", (*note).singleSelection),
		mygo.Separator(),
		chorded("Expand Selection to Line", "CmdOrCtrl+L", ui.KeyL, editor.SelectLine),
		chorded("Quick Add Next", "CmdOrCtrl+D", ui.KeyD, editor.SelectNext),
		do("Quick Skip Next (Ctrl+K, Ctrl+D)", "", (*note).skipNext),
		run("Select All Occurrences", "", editor.SelectAllMatches),
		mygo.Separator(),
		run("Soft Undo", "CmdOrCtrl+U", editor.UndoSelection),
		run("Soft Redo", "CmdOrCtrl+Shift+U", editor.RedoSelection),
	}}
}
