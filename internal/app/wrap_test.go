package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Markdown wraps and plain text doesn't, until Word Wrap is toggled: then
// every tab follows it, and the session keeps it. A wrapped long line
// takes more than one row.
func TestWordWrap(t *testing.T) {
	dir := t.TempDir()
	sdir := filepath.Join(dir, "Session")
	w := newGroup(newSession(sdir)).newWorkspace()
	long := strings.Repeat("word ", 400) + "\n"
	txt := testNote(t, filepath.Join(dir, "a.txt"), long)
	md := testNote(t, filepath.Join(dir, "b.md"), long)
	w.add(txt, false)
	w.add(md, false)
	w.choose(txt)
	tt := ui.NewTester(w.view, 900, 400)
	tt.Frame()
	if txt.code.SoftWrap || !w.wraps(md) {
		t.Fatalf("by default: text wraps %v, Markdown %v", txt.code.SoftWrap, w.wraps(md))
	}
	row := txt.code.LineTop(1) - txt.code.LineTop(0) // a line's one row

	w.toggleWrap() // the text tab doesn't wrap: it turns wrap on
	tt.Frame()
	tt.Frame()
	if !txt.code.SoftWrap || !w.wraps(md) {
		t.Fatalf("after turning wrap on: text %v, Markdown %v", txt.code.SoftWrap, w.wraps(md))
	}
	if h := txt.code.LineTop(1) - txt.code.LineTop(0); h < 2*row {
		t.Fatalf("a wrapped long line is %v high, a row %v", h, row)
	}

	w.choose(md)
	md.togglePreview() // the live preview always wraps
	w.toggleWrap()     // off, Markdown too
	tt.Frame()
	if md.code.SoftWrap || w.wraps(txt) {
		t.Fatalf("after turning wrap off: Markdown %v, text %v", md.code.SoftWrap, w.wraps(txt))
	}
	if err := w.saveSessionNow(); err != nil {
		t.Fatal(err)
	}
	r := newGroup(newSession(sdir)).newWorkspace()
	r.restore()
	if wrap := r.group().wrap; wrap == nil || *wrap || r.wraps(r.notes[1]) {
		t.Fatalf("the session lost Word Wrap: %v", wrap)
	}
}
