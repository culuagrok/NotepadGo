package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The window follows its state through signals, as MyGo 1.0 builds it:
// typing, switching tabs, multiple selections, zoom, word wrap, the
// preview, the find panel and a new tab leave no read untracked, no
// signal written while the view is made and no effect that never runs
// again.
func TestReactiveWindow(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "foo bar foo\n"), false)
	w.add(testNote(t, filepath.Join(dir, "b.md"), "# Hi\n\ntext\n"), false)
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	tt.Type("x")
	tt.Frame()
	w.choose(w.notes[0])
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyD)
	tt.Key(ui.Ctrl, ui.KeyD)
	tt.Frame()
	w.zoomIn()
	tt.Frame()
	w.toggleWrap()
	tt.Frame()
	w.active().togglePreview()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	tt.Type("foo")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	w.newTab()
	tt.Frame()
	for _, want := range []string{"a.txt", "b.md", "Untitled 1", "108%"} {
		if !tt.HasText(want) {
			t.Errorf("the window lacks %q: %q", want, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("signals written while the view is made: %v", o)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("effects that never run again: %v", st)
	}
}
