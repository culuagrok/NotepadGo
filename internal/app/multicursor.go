package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Multiple selections, as Sublime Text edits with them: Ctrl+D adds the
// next occurrence of the selection, Ctrl+K, Ctrl+D skips it instead,
// Ctrl+Shift+L splits the selections into lines, Ctrl+Alt+Up and Down add
// a caret above and below, Alt+F3 selects every occurrence, Ctrl+U undoes
// the last change of the selections, Alt+click adds a caret and
// Alt+Shift+drag selects a column; Escape goes back to one. The command
// palette lists the actions and the status bar counts the selections.

// selectionBindings are the editor's bindings NotepadGo changes, as
// Sublime Text has them.
var selectionBindings = []editor.Binding{
	// Leave Alt+F5 to uudecode instead of the editor's diff navigation.
	{Mods: ui.Alt, Key: ui.KeyF5, Command: editor.NoCommand},
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyL, Command: editor.SplitSelectionIntoLines},
}

// editorInput sees the input of n's editor before it: the chords of
// Ctrl+K.
func (n *note) editorInput(ev editor.InputEvent) bool {
	if n.ws != nil && n.ws.group().prefs != nil {
		switch ev.Kind {
		case editor.InputPointerDown:
			n.ws.chordState = pendingKeys{}
		case editor.InputKeyDown:
			return n.ws.dispatch("editor", ui.KeyShortcut{Mods: ev.Mods, Key: ev.Key})
		}
		return false
	}
	switch ev.Kind {
	case editor.InputPointerDown:
		n.chordK = false
	case editor.InputKeyDown:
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

// sublimeKeywords find the editor's commands in the palette by the names
// of Sublime Text's menus too.
var sublimeKeywords = map[editor.Command]string{
	editor.ReverseLines:             "permute lines reverse",
	editor.UniqueLines:              "permute lines unique dedupe duplicate",
	editor.SortLines:                "case sensitive",
	editor.SortLinesCaseInsensitive: "case insensitive",
	editor.Uppercase:                "convert case upper",
	editor.Lowercase:                "convert case lower",
	editor.TitleCase:                "convert case title",
	editor.Indent:                   "line indent",
	editor.Outdent:                  "line unindent",
	editor.Transpose:                "text transpose swap characters",
	editor.MoveToBracket:            "goto jump to matching bracket",
	editor.SelectToBracket:          "expand selection to brackets",
	editor.SelectLarger:             "expand selection to scope",
	editor.MoveLinesUp:              "swap line up",
	editor.MoveLinesDown:            "swap line down",
	editor.DuplicateLinesDown:       "duplicate line",
	editor.DeleteToLineEnd:          "delete to end",
	editor.DeleteToLineStart:        "delete to beginning",
}

// Use the familiar selection names in the palette, with shortcuts from
// the editor's actual bindings.
var selectionTitles = map[editor.Command]string{
	editor.SplitSelectionIntoLines: "Split into Lines",
	editor.AddCursorAbove:          "Add Previous Line",
	editor.AddCursorBelow:          "Add Next Line",
	editor.SelectLine:              "Expand Selection to Line",
	editor.SelectNext:              "Quick Add Next",
	editor.SelectAllMatches:        "Select All Occurrences",
	editor.UndoSelection:           "Soft Undo",
	editor.RedoSelection:           "Soft Redo",
}
