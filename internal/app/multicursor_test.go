package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// editing returns a window showing a file holding text, with the caret at
// its start, and its note.
func editing(t *testing.T, text string) (*ui.Tester, *note) {
	t.Helper()
	w := newGroup(nil).newWorkspace()
	n := testNote(t, filepath.Join(t.TempDir(), "a.txt"), text)
	w.add(n, false)
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	tt.Frame()
	n.code.Select(0, 0)
	tt.Frame()
	return tt, n
}

// Ctrl+D adds the next occurrence; Ctrl+K, Ctrl+D skips it for the one
// after; typing then replaces every selection. The status bar counts
// them.
func TestQuickAddAndSkip(t *testing.T) {
	tt, n := editing(t, "foo bar foo baz foo\n")
	tt.Key(ui.Ctrl, ui.KeyD) // the word at the caret
	tt.Key(ui.Ctrl, ui.KeyD) // the second foo
	tt.Frame()
	if k := len(n.code.Selections()); k != 2 || !tt.HasText("2 selections") {
		t.Fatalf("after Ctrl+D twice: %d selections, %q", k, tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Key(ui.Ctrl, ui.KeyD) // skips the second foo for the third
	tt.Frame()
	sels := n.code.Selections()
	if len(sels) != 2 || sels[0] != (editor.Selection{Anchor: 0, Head: 3}) || n.code.Selection() != (editor.Selection{Anchor: 16, Head: 19}) {
		t.Fatalf("after Ctrl+K, Ctrl+D: %v, newest %v", sels, n.code.Selection())
	}
	tt.Type("X")
	tt.Frame()
	if n.text() != "X bar foo baz X\n" {
		t.Fatalf("typing over the selections: %q", n.text())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if k := len(n.code.Selections()); k != 1 || tt.HasText("selections") {
		t.Fatalf("Escape leaves %d selections", k)
	}
}

// Ctrl+Shift+L splits a selection into one per line, as Sublime Text's
// does; End then takes every caret to its line's end.
func TestSplitIntoLines(t *testing.T) {
	tt, n := editing(t, "a\nbb\nccc")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyL)
	tt.Frame()
	if k := len(n.code.Selections()); k != 3 {
		t.Fatalf("split into %d selections, want 3", k)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Type(";")
	tt.Frame()
	if n.text() != "a;\nbb;\nccc;" {
		t.Fatalf("after typing at each line's end: %q", n.text())
	}
}

// Ctrl+Alt+Down adds a caret below, and Ctrl+Alt+Up takes the last one
// back; Ctrl+U takes back the last occurrence Ctrl+D added.
func TestAddCursorBelowAndSoftUndo(t *testing.T) {
	tt, n := editing(t, "one\ntwo\nthree\n")
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyDown)
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyDown)
	tt.Frame()
	if k := len(n.code.Selections()); k != 3 {
		t.Fatalf("after Ctrl+Alt+Down twice: %d carets", k)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyUp)
	tt.Frame()
	if k := len(n.code.Selections()); k != 2 {
		t.Fatalf("after Ctrl+Alt+Up: %d carets, want 2", k)
	}
	tt.Type("> ")
	tt.Frame()
	if n.text() != "> one\n> two\nthree\n" {
		t.Fatalf("typing at the carets: %q", n.text())
	}

	tt, n = editing(t, "a a a a\n")
	for range 3 {
		tt.Key(ui.Ctrl, ui.KeyD)
	}
	tt.Key(ui.Ctrl, ui.KeyU)
	tt.Frame()
	if k := len(n.code.Selections()); k != 2 {
		t.Fatalf("Ctrl+D three times, then Ctrl+U: %d selections, want 2", k)
	}
}

// A chord of Ctrl+K other than Ctrl+K, Ctrl+D runs the editor's command,
// and the key after it is typed as usual.
func TestOtherChords(t *testing.T) {
	tt, n := editing(t, "x\n")
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Key(ui.Ctrl, ui.KeyJ) // unfold all: nothing to unfold
	tt.Type("y")
	tt.Frame()
	if n.text() != "yx\n" || n.chordK {
		t.Fatalf("after Ctrl+K, Ctrl+J and typing: %q, chord pending %v", n.text(), n.chordK)
	}
	// A menu item's shortcut ending a chord ends it (the menu takes the
	// key first).
	tt.Key(ui.Ctrl, ui.KeyK)
	if !n.chord(ui.Ctrl, ui.Key0) || n.chordK {
		t.Fatal("the menu's Ctrl+0 did not end the chord")
	}
	if n.chord(ui.Ctrl, ui.Key0) {
		t.Fatal("a chord ended twice")
	}
}

// Alt+Enter in the find panel selects every match and goes back to the
// text, as Sublime Text's Find All: typing then edits them all.
func TestFindAllAltEnter(t *testing.T) {
	tt, n := editing(t, "foo bar foo baz foo\n")
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	tt.Frame()
	tt.Type("foo")
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if k := len(n.code.Selections()); k != 3 || !n.code.Focused() || tt.HasText("Find:") {
		t.Fatalf("after Alt+Enter: %d selections, editor focused %v, panel open %v", k, n.code.Focused(), tt.HasText("Find:"))
	}
	tt.Type("X")
	tt.Frame()
	if n.text() != "X bar X baz X\n" {
		t.Fatalf("typing over every match: %q", n.text())
	}
}
