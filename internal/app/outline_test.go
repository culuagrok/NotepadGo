package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestHeadings(t *testing.T) {
	src := "# Title\n\nintro\n\n## One *two* `three`\n\n```\n# not a heading\n```\n\nSetext\n------\n\n> ### Quoted\n"
	got := headings(parser.New(parser.Default), src)
	want := []heading{{1, "Title", 0}, {2, "One two three", 4}, {2, "Setext", 10}, {3, "Quoted", 13}}
	if !slices.Equal(got, want) {
		t.Fatalf("headings = %v, want %v", got, want)
	}
	for line, i := range map[int]int{0: 0, 3: 0, 4: 1, 9: 1, 10: 2, 20: 3} {
		if c := current(want, line); c != i {
			t.Errorf("current(%d) = %d, want %d", line, c, i)
		}
	}
	if c := current(want[1:], 0); c != -1 {
		t.Errorf("current above the first heading = %d", c)
	}
}

// A Markdown document shows its outline at the right: a click on a
// heading takes the caret to it, the heading the caret is under is
// marked, and View > Outline hides it in every window. A text file and a
// sticky note show none. NOTEPAD_SNAPSHOT=<file.png> saves the frame.
func TestOutline(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("# Bun Proxy Architecture\n\n")
	for _, sec := range []string{"Overview", "Request flow", "Caching", "Deployment"} {
		b.WriteString("## " + sec + "\n\n" + strings.Repeat("Some text.\n\n", 12))
		b.WriteString("### Details of " + strings.ToLower(sec) + "\n\n" + strings.Repeat("More text.\n\n", 6))
	}
	w := newGroup(nil).newWorkspace()
	md := testNote(t, filepath.Join(dir, "a.md"), b.String())
	txt := testNote(t, filepath.Join(dir, "b.txt"), "# not markdown\n")
	w.add(txt, false)
	w.add(md, false)
	tt := ui.NewTester(w.view, 1000, 600)
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"OUTLINE", "Bun Proxy Architecture", "Overview", "Details of caching", "Deployment"} {
		if !tt.HasText(want) {
			t.Fatalf("the outline lacks %q: %q", want, tt.Texts())
		}
	}
	if p := os.Getenv("NOTEPAD_SNAPSHOT"); p != "" {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	if err := tt.Click("Caching"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	hs := headings(parser.New(parser.Default), md.text())
	i := slices.IndexFunc(hs, func(h heading) bool { return h.title == "Caching" })
	if line := md.code.CursorPos().Line; line != hs[i].line {
		t.Fatalf("after clicking Caching the caret is on line %d, want %d", line, hs[i].line)
	}
	if first, _ := md.code.VisibleLines(); first > hs[i].line || hs[i].line-first > 1 {
		t.Errorf("Caching, line %d, is not at the top: the first line shown is %d", hs[i].line, first)
	}
	// Dragging the line at its left edge resizes it, in every window and
	// for the next launch.
	g := w.group()
	edge := float32(1000 - outlineWidth - 1)
	tt.Drag(ui.Point{X: edge + 0.5, Y: 300}, ui.Point{X: edge - 99.5, Y: 300})
	tt.Frame()
	if wd := g.outlineWidth.Peek(); wd != outlineWidth+100 {
		t.Fatalf("dragged 100 to the left, the outline is %v wide", wd)
	}
	if d, _ := g.snapshot(); d.OutlineWidth != outlineWidth+100 {
		t.Errorf("the session keeps the width %v", d.OutlineWidth)
	}
	tt.Drag(ui.Point{X: edge - 99.5, Y: 300}, ui.Point{X: 10, Y: 300})
	tt.Frame()
	if wd := g.outlineWidth.Peek(); wd != outlineMaxWidth {
		t.Errorf("dragged far, the outline is %v wide, want at most %v", wd, outlineMaxWidth)
	}
	w.choose(txt)
	tt.Frame()
	if tt.HasText("OUTLINE") {
		t.Fatal("a text file shows an outline")
	}
	w.choose(md)
	tt.Frame()
	w.toggleOutline()
	tt.Frame()
	if tt.HasText("OUTLINE") || w.group().outlineOn() {
		t.Fatal("View > Outline did not hide it")
	}
	w.toggleOutline()
	tt.Frame()
	if !tt.HasText("OUTLINE") {
		t.Fatal("View > Outline did not show it again")
	}
	// The editor, made anew beside it, still edits.
	before := md.text()
	tt.ClickAt(ui.Point{X: 100, Y: 300})
	tt.Type("x")
	tt.Frame()
	if md.text() == before {
		t.Fatal("typing after showing the outline again changed nothing")
	}
	w.sticky = true
	w.redraw()
	tt.Frame()
	if tt.HasText("OUTLINE") {
		t.Fatal("a sticky note shows an outline")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("signals written while the view is made: %v", o)
	}
}
