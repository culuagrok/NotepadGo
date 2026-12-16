package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/textfile"
)

// editNote is an untitled note holding text, with the selections sels.
func editNote(text string, sels ...editor.Selection) *note {
	n := newNote("", textfile.File{Text: text, Encoding: textfile.DefaultEncoding, EOL: "lf"}, textfile.Stamp{})
	if len(sels) > 0 {
		n.code.SetSelections(sels...)
	}
	return n
}

func sel(a, z int) editor.Selection { return editor.Selection{Anchor: a, Head: z} }

// selected returns the texts of n's selections, in order.
func selected(n *note) []string {
	var out []string
	text := n.code.Buffer.String()
	for _, s := range sortedSels(n.code.Selections()) {
		out = append(out, text[s.Start():s.End()])
	}
	return out
}

// reversing makes shuffle reverse, predictably.
func reversing(t *testing.T) {
	old := shuffle
	shuffle = func(n int, swap func(i, j int)) {
		for i := 0; i < n/2; i++ {
			swap(i, n-1-i)
		}
	}
	t.Cleanup(func() { shuffle = old })
}

func TestShuffleLines(t *testing.T) {
	reversing(t)
	// A caret alone: every line.
	n := editNote("a\nb\nc", sel(0, 0))
	n.shuffleLines()
	if got := n.code.Buffer.String(); got != "c\nb\na" {
		t.Fatalf("all lines %q", got)
	}
	if n.text() != "c\nb\na" {
		t.Fatal("the note does not follow the edit")
	}
	// A selection: its lines only; one step of undo.
	n = editNote("x\na\nb\nc\ny", sel(2, 7))
	n.shuffleLines()
	if got := n.code.Buffer.String(); got != "x\nc\nb\na\ny" {
		t.Fatalf("selected lines %q", got)
	}
	n.code.Run(editor.Undo)
	if got := n.code.Buffer.String(); got != "x\na\nb\nc\ny" {
		t.Fatalf("undo %q", got)
	}
}

func TestPermuteSelections(t *testing.T) {
	text := "pear, Apple, fig, apple, pear"
	words := func() []editor.Selection {
		var out []editor.Selection
		at := 0
		for _, w := range strings.Split(text, ", ") {
			out = append(out, sel(at, at+len(w)))
			at += len(w) + 2
		}
		return out
	}
	for _, c := range []struct {
		name string
		op   permutation
		want string
	}{
		{"sort", sortSels, "Apple, apple, fig, pear, pear"},
		{"sort case", sortSelsCase, "Apple, apple, fig, pear, pear"},
		{"reverse", reverseSels, "pear, apple, fig, Apple, pear"},
		{"unique", uniqueSels, "pear, Apple, fig, apple, "},
	} {
		n := editNote(text, words()...)
		n.permuteSelections(c.op)
		if got := n.code.Buffer.String(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if len(n.code.Selections()) != 5 {
			t.Errorf("%s: %d selections", c.name, len(n.code.Selections()))
		}
	}
	// Each selection selects the text it got.
	n := editNote("bb a", sel(0, 2), sel(3, 4))
	n.permuteSelections(sortSels)
	if got := n.code.Buffer.String(); got != "a bb" || !slices.Equal(selected(n), []string{"a", "bb"}) {
		t.Fatalf("%q, selected %q", got, selected(n))
	}
	// One selection is left as it is.
	n = editNote("b a", sel(0, 3))
	n.permuteSelections(reverseSels)
	if n.code.Buffer.String() != "b a" {
		t.Fatal("a single selection was permuted")
	}
	reversing(t)
	n = editNote("1 2 3", sel(0, 1), sel(2, 3), sel(4, 5))
	n.permuteSelections(shuffleSels)
	if got := n.code.Buffer.String(); got != "3 2 1" {
		t.Fatalf("shuffle %q", got)
	}
}

func TestSwapCase(t *testing.T) {
	n := editNote("Hello Wörld", sel(0, len("Hello Wörld")))
	n.swapCase()
	if got := n.code.Buffer.String(); got != "hELLO wÖRLD" {
		t.Fatalf("selection %q", got)
	}
	// A caret: the word at it.
	n = editNote("one Tiếng two", sel(6, 6))
	n.swapCase()
	if got := n.code.Buffer.String(); got != "one tIẾNG two" {
		t.Fatalf("word %q", got)
	}
}

func TestInvertSelection(t *testing.T) {
	n := editNote("0123456789", sel(2, 4), sel(6, 7))
	n.invertSelection()
	if got := selected(n); !slices.Equal(got, []string{"01", "45", "789"}) {
		t.Fatalf("inverted %q", got)
	}
	n = editNote("abc", sel(0, 3))
	n.invertSelection()
	if got := n.code.Selections(); len(got) != 1 || !got[0].Empty() {
		t.Fatalf("all selected, inverted: %+v", got)
	}
}

func TestExpandSelectionToParagraph(t *testing.T) {
	text := "one\ntwo\n\nthree\nfour\n\nfive"
	n := editNote(text, sel(5, 5))
	n.selectParagraphs()
	if got := selected(n); !slices.Equal(got, []string{"one\ntwo\n"}) {
		t.Fatalf("paragraph %q", got)
	}
	n = editNote(text, sel(5, 12))
	n.selectParagraphs()
	if got := selected(n); !slices.Equal(got, []string{"one\ntwo\n\nthree\nfour\n"}) {
		t.Fatalf("two paragraphs %q", got)
	}
	n = editNote(text, sel(23, 23))
	n.selectParagraphs()
	if got := selected(n); !slices.Equal(got, []string{"five"}) {
		t.Fatalf("last paragraph %q", got)
	}
}

func TestExpandSelectionToIndentation(t *testing.T) {
	text := "func f() {\n\tif x {\n\t\ta()\n\n\t\tb()\n\t}\n\tc()\n}"
	at := strings.Index(text, "a()")
	n := editNote(text, sel(at, at))
	n.selectIndentation()
	if got := selected(n); !slices.Equal(got, []string{"\t\ta()\n\n\t\tb()"}) {
		t.Fatalf("inner block %q", got)
	}
	at = strings.Index(text, "c()")
	n = editNote(text, sel(at, at))
	n.selectIndentation()
	if got := selected(n); !slices.Equal(got, []string{"\tif x {\n\t\ta()\n\n\t\tb()\n\t}\n\tc()"}) {
		t.Fatalf("outer block %q", got)
	}
}

func TestWrapParagraph(t *testing.T) {
	text := "Title\n\nThe quick brown fox jumps over the lazy dog and keeps running far away.\n\nend"
	n := editNote(text, sel(10, 10))
	n.wrapParagraphs(20)
	want := "Title\n\nThe quick brown fox\njumps over the lazy\ndog and keeps\nrunning far away.\n\nend"
	if got := n.code.Buffer.String(); got != want {
		t.Fatalf("wrapped:\n%s", got)
	}
	// Wrapped lines join again at a larger width.
	n.code.SetSelections(sel(10, 10))
	n.wrapParagraphs(80)
	if got := n.code.Buffer.String(); got != text {
		t.Fatalf("rejoined:\n%s", got)
	}
	for _, c := range []struct{ in, want string }{
		{"- a list item whose text is long", "- a list item\n  whose text is\n  long"},
		{"> a quote whose text is long", "> a quote whose\n> text is long"},
		{"  1. numbered item text here", "  1. numbered\n     item text\n     here"},
		{"日本語日本語 日本語日本語", "日本語日本語\n日本語日本語"},
	} {
		if got := wrapText(c.in, 16); got != c.want {
			t.Errorf("wrapText(%q) =\n%s\nwant\n%s", c.in, got, c.want)
		}
	}
}

func TestPasteAndIndent(t *testing.T) {
	text := "func f() {\n\tif x {\n\t\t\n\t}\n}"
	at := strings.Index(text, "\t\t\n") + 2
	n := editNote(text, sel(at, at))
	n.pasteAndIndent("    for {\r\n        g()\r\n\r\n    }")
	want := "func f() {\n\tif x {\n\t\tfor {\n\t\t    g()\n\n\t\t}\n\t}\n}"
	if got := n.code.Buffer.String(); got != want {
		t.Fatalf("pasted:\n%q\nwant\n%q", got, want)
	}
	if s := n.code.Selection(); !s.Empty() || s.Head != strings.Index(want, "}\n\t}")+1 {
		t.Fatalf("caret at %+v", s)
	}
}

// The commands are in the command palette, by Sublime Text's names.
func TestEditCommandsInPalette(t *testing.T) {
	w := newGroup(nil).newWorkspace()
	w.add(testNote(t, filepath.Join(t.TempDir(), "a.txt"), "hello world"), false)
	tt := ui.NewTester(w.view, 800, 500)
	defer tt.Close()
	tt.Frame()
	n := w.active()
	n.code.SetSelections(sel(0, 11))
	runPalette(t, tt, "swap case")
	if got := n.code.Buffer.String(); got != "HELLO WORLD" {
		t.Fatalf("Swap Case from the palette: %q", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	tt.Type("permute")
	tt.Frame()
	for _, want := range []string{"Permute Lines · Shuffle", "Permute Selections · Sort", "Permute Selections · Shuffle", "Reverse Lines", "Unique Lines"} {
		if !tt.HasText(want) {
			t.Errorf("the palette lacks %q for permute: %q", want, tt.Texts())
		}
	}
}
