package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// found searches text for q and returns the matches as "line:match".
func found(t *testing.T, text string, q searchQuery) []string {
	t.Helper()
	re, err := q.compile()
	if err != nil {
		t.Fatal(err)
	}
	var r searchResult
	r.add(context.Background(), searchDoc{tab: "a"}, text, q, re)
	var out []string
	for _, row := range r.rows {
		if row.header {
			continue
		}
		if text[row.start:row.end] != row.match || row.snippet[row.from:row.to] != strings.ReplaceAll(row.match, "\t", " ") {
			t.Errorf("offsets of %+v", row)
		}
		out = append(out, string(rune('0'+row.line))+":"+row.match)
	}
	return out
}

func TestSearchText(t *testing.T) {
	text := "Ghi chú một\n\tghi chúng ta\nend. GHI CHÚ_2\na.b aXb\n"
	for _, tc := range []struct {
		q    searchQuery
		want []string
	}{
		{searchQuery{text: "ghi chú"}, []string{"0:Ghi chú", "1:ghi chú", "2:GHI CHÚ"}},
		{searchQuery{text: "ghi chú", word: true}, []string{"0:Ghi chú"}},
		{searchQuery{text: "ghi chú", matchCase: true}, []string{"1:ghi chú"}},
		{searchQuery{text: "a.b"}, []string{"3:a.b"}},
		{searchQuery{text: "a.b", regex: true}, []string{"3:a.b", "3:aXb"}},
		{searchQuery{text: "^e\\w+", regex: true}, []string{"2:end"}},
		{searchQuery{text: "x*", regex: true}, []string{"3:X"}},
		{searchQuery{text: "zzz"}, nil},
	} {
		if got := found(t, text, tc.q); !slices.Equal(got, tc.want) {
			t.Errorf("%+v: %q, want %q", tc.q, got, tc.want)
		}
	}
	if _, err := (searchQuery{text: "(", regex: true}).compile(); err == nil {
		t.Error("an invalid expression compiled")
	}
}

func TestSearchLimits(t *testing.T) {
	q := searchQuery{text: "a", word: true}
	re, _ := q.compile()
	var r searchResult
	// The whole words come after more partial ones than are asked for at first.
	r.add(context.Background(), searchDoc{tab: "a"}, strings.Repeat("aa ", 3000)+strings.Repeat("a ", searchDocHits+1), q, re)
	if r.hits != searchDocHits || !r.rows[0].more || !r.limited {
		t.Fatalf("hits=%d head=%+v", r.hits, r.rows[0])
	}
	long := strings.Repeat("ă", 500) + "needle" + strings.Repeat("ê", 500)
	snippet, from, to := snippetOf(long, strings.Index(long, "needle"), strings.Index(long, "needle")+6)
	if snippet[from:to] != "needle" || !strings.HasPrefix(snippet, "…ă") || !strings.HasSuffix(snippet, "ê…") || len([]rune(snippet)) != snippetRunes+2 {
		t.Fatalf("%q %d %d", snippet, from, to)
	}
}

func TestSearchFilesLeavesOut(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	open := put("open.txt", []byte("needle"))
	put("sub/plain.txt", []byte("one\r\nneedle"))
	put("wide.txt", []byte("\xff\xfen\x00e\x00e\x00d\x00l\x00e\x00"))
	put("program.bin", []byte("\x00\x01needle"))
	put("huge.log", append(make([]byte, searchFileSize), "needle"...))
	put(".git/config", []byte("needle"))
	tabs := []searchDoc{{tab: "t", path: open, title: "open.txt", text: "unsaved"}}
	q := searchQuery{text: "needle", files: true}
	re, _ := q.compile()
	var last searchResult
	finished := false
	runSearch(context.Background(), q, re, tabs, func() []searchDoc { return nearbyDocs(context.Background(), dir, tabs, nil) },
		func(r searchResult, done bool) { last, finished = r, done })
	var titles []string
	for _, r := range last.rows {
		if r.header {
			titles = append(titles, r.doc.title)
		}
	}
	slices.Sort(titles)
	if !finished || !slices.Equal(titles, []string{"plain.txt", "wide.txt"}) || last.skipped != 1 {
		t.Fatalf("finished=%v %q skipped=%d", finished, titles, last.skipped)
	}
}

// A long text is searched a chunk at a time: every match counts once, on
// its line, and a search given up stops at the next chunk.
func TestSearchChunks(t *testing.T) {
	text := strings.Repeat(strings.Repeat("x", 99)+"\n", 3*searchChunk/100) + "needle\n"
	at := []int{0, searchChunk - 3, searchChunk + 50, 2*searchChunk + 7}
	b := []byte(text)
	for _, i := range at {
		copy(b[i-i%100:], "needle")
	}
	text = string(b)
	q := searchQuery{text: "NEEDLE"}
	re, _ := q.compile()
	var r searchResult
	r.add(context.Background(), searchDoc{tab: "a"}, text, q, re)
	if r.hits != len(at)+1 {
		t.Fatalf("%d matches", r.hits)
	}
	for _, row := range r.rows[1:] {
		if text[row.start:row.end] != "needle" || row.line != strings.Count(text[:row.start], "\n") {
			t.Fatalf("%+v", row)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	eachMatch(ctx, text, re, true, func(int, int) bool { calls++; cancel(); return true })
	if calls > 2 {
		t.Fatalf("went on for %d matches", calls)
	}
}

// Enter right after typing opens a match of what was typed, not of the
// results still showing.
func TestSearchEnterBeforeResults(t *testing.T) {
	dir := t.TempDir()
	w := newGroup(nil).newWorkspace()
	w.add(testNote(t, filepath.Join(dir, "a.txt"), "foo"), false)
	b := testNote(t, filepath.Join(dir, "b.txt"), "foobar")
	w.add(b, false)
	w.choose(w.notes[0])
	tt := ui.NewTester(w.view, 900, 640)
	defer tt.Close()
	tt.Frame()
	w.notesSearch().files.Set(false)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	tt.Type("foo")
	waitText(t, tt, "2 matches in 2 documents")
	tt.Type("bar")
	tt.Key(0, ui.KeyEnter)
	for deadline := time.Now().Add(5 * time.Second); w.notesSearch().open.Peek() && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
	if w.active() != b || b.code.SelectedText() != "foobar" {
		t.Fatalf("opened %q, selected %q", w.active().title(), w.active().code.SelectedText())
	}
}

// waitText runs frames until text shows.
func waitText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !tt.HasText(text); {
		if time.Now().After(deadline) {
			t.Fatalf("%q does not show: %q", text, tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
}

func TestSearchAllNotes(t *testing.T) {
	dir := t.TempDir()
	g := newGroup(nil)
	w := g.newWorkspace()
	first := testNote(t, filepath.Join(dir, "trip.md"), "# Hội An\n\nBook the train to Huế\n\nPack a rain coat")
	w.add(first, false)
	loose := w.untitledNote()
	w.add(loose, false)
	loose.setText(strings.Repeat("line\n", 200) + "ask about the train times\ntrain again")
	loose.updateEdited()
	note := w.noteWith(testNote(t, filepath.Join(dir, "sticky.txt"), "buy TRAIN tickets"))
	testNote(t, filepath.Join(dir, "budget.csv"), "item,cost\ntrain,42")
	g.focus(w)
	w.choose(first)
	tt := ui.NewTester(w.view, 900, 640)
	defer tt.Close()
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	tt.Type("train")
	waitText(t, tt, "5 matches in 4 documents")
	paperSnapshot(t, tt, "search-light")
	tt.SetDark(true)
	tt.Frame()
	paperSnapshot(t, tt, "search-dark")
	tt.SetDark(false)
	// The keys pass headings: the second match is in the unsaved note.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if w.active() != loose || loose.code.SelectedText() != "train" || loose.code.CursorPos().Line != 200 {
		t.Fatalf("active=%q selected=%q line=%d", w.active().title(), loose.code.SelectedText(), loose.code.CursorPos().Line)
	}
	if a, b := loose.code.VisibleLines(); a > 200 || b < 200 {
		t.Fatalf("match out of view: lines %d to %d", a, b)
	}
	paperSnapshot(t, tt, "search-opened")
	tt.Key(0, ui.KeyF3)
	tt.Frame()

	// The selection is what it looks for next time.
	loose.code.Select(0, 4)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if q := w.notesSearch().query.Peek(); q != "line" {
		t.Fatalf("query from the selection: %q", q)
	}
	waitText(t, tt, "200 matches in 1 document")
	// A match of another window's note selects it there.
	tt.Type("buy tr")
	waitText(t, tt, "1 match in 1 document")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := note.active().code.SelectedText(); got != "buy TR" {
		t.Fatalf("sticky note selected %q", got)
	}
	// A file opens in a tab.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	w.notesSearch().query.Set("")
	tt.Frame()
	w.choose(first)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	tt.Type("train,4")
	waitText(t, tt, "budget.csv")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if n := w.active(); n.title() != "budget.csv" || n.code.SelectedText() != "train,4" {
		t.Fatalf("opened %q, selected %q", n.title(), n.code.SelectedText())
	}
	// An invalid expression says so and keeps the dialog.
	w.notesSearch().regex.Set(true)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	tt.Type("(")
	waitText(t, tt, "Invalid regex: ")
	paperSnapshot(t, tt, "search-invalid")
}

func TestShowMatchAfterEdit(t *testing.T) {
	tt, n := editing(t, "one\ntwo\nthree")
	defer tt.Close()
	n.setText("zero\none\ntwo")
	n.showMatch(searchRow{start: 8, end: 13, match: "three", line: 2}, searchQuery{text: "three"})
	if n.code.SelectedText() != "" || n.code.CursorPos().Line != 2 {
		t.Fatalf("selected %q on line %d", n.code.SelectedText(), n.code.CursorPos().Line)
	}
}
