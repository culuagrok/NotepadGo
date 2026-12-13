package app

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"notepad/internal/textfile"
)

func mobileTest(t *testing.T, a *mobileApp, w, h float32) (*ui.Tester, func(string)) {
	t.Helper()
	registerPaperFonts()
	tt := ui.NewTester(a.view, w, h)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	return tt, func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
}

func mobileSample() *mobileApp {
	a := newMobileApp()
	for i, name := range []string{"Reading list", "Japanese practice", "Groceries", "Field notes", "Hội An weekend.md"} {
		text := []string{"The Summer Book\nA Room of One’s Own", "朝の散歩 · A morning walk", "Ginger, limes, jasmine rice\nFresh mint", "The first rain of the season.\n\nThe whole street smells like wet leaves and coffee.", "Friday · Old town\n\nWalk along the river before sunset. Pick up lanterns at the night market.\n\nSaturday · By bike\n\n07:00  Coffee by the river\n08:30  Ride to An Bàng beach\n12:00  Lunch at the market"}[i]
		a.notes = append(a.notes, &mobileNote{mobileRecord: mobileRecord{ID: newID(), Body: newID(), Name: name, Text: text, Encoding: "utf-8", EOL: "lf", Pinned: i >= 3, Paper: i == 3, Modified: time.Now().Add(time.Duration(i-5) * time.Hour)}})
	}
	return a
}

func mobileFrame(t *testing.T, tt *ui.Tester, name string) {
	if dir := os.Getenv("NOTEPAD_MOBILE_DOCS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMobileWriting(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 390, 780)
	mobileFrame(t, tt, "notes")
	r, ok := tt.Find("New note")
	if !ok || r.H < 48 {
		t.Fatalf("new note target: %v", r)
	}
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	tt.Frame()
	tt.Frame()
	if a.active.Peek() == nil || !tt.Focused("Note text") {
		t.Fatalf("new note focus: %q", tt.Texts())
	}
	tt.Type("Hội An · 朝の散歩")
	tt.Frame()
	d := a.active.Peek()
	if d.Text != "Hội An · 朝の散歩" || len(a.notes) != 6 {
		t.Fatalf("typing: %q", d.Text)
	}
	mobileFrame(t, tt, "typing")
	click("Undo")
	if d.Text != "" {
		t.Fatalf("undo: %q", d.Text)
	}
	click("Redo")
	click("Done")
	if tt.Focused("Note text") {
		t.Fatal("Done left editor focused")
	}
	click("Back to Notes")
	click("Hội An weekend.md")
	trip := a.active.Peek()
	if tt.Focused("Note text") {
		t.Fatal("opening an existing note raised keyboard")
	}
	mobileFrame(t, tt, "read")
	click("Paper")
	if !trip.Paper || !trip.editor.paper {
		t.Fatal("paper not applied")
	}
	mobileFrame(t, tt, "paper")
	tt.Resize(768, 720)
	tt.Frame()
	tt.Frame()
	mobileFrame(t, tt, "wide")
	if !tt.HasText("Notes") || a.active.Peek() != trip {
		t.Fatalf("wide: %q", tt.Texts())
	}
	click("Hội An · 朝の散歩")
	if a.active.Peek() != d || !d.editor.code.Buffer.CanUndo() {
		t.Fatal("lost per-note undo history")
	}
	tt.Resize(320, 550)
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.active.Peek() != nil {
		t.Fatal("back did not show Notes")
	}
	click("New note")
	click("Done")
	click("Back to Notes")
	if len(a.notes) != 6 {
		t.Fatal("blank draft persisted")
	}
}

func TestMobileFind(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 320, 480)
	click("Hội An weekend.md")
	click("Find")
	tt.Type("river")
	tt.Frame()
	tt.Frame()
	mobileFrame(t, tt, "find")
	if !tt.HasText("1 / 2") {
		t.Fatalf("matches %q", tt.Texts())
	}
	click("Next match")
	if !tt.HasText("2 / 2") {
		t.Fatal(tt.Texts())
	}
	click("Replace…")
	if err := tt.Focus("Replacement"); err != nil {
		t.Fatal(err)
	}
	tt.Type("lake")
	tt.Frame()
	click("Replace all")
	d := a.active.Peek()
	if strings.Count(d.Text, "lake") != 2 {
		t.Fatal(d.Text)
	}
	click("Close Find")
	if tt.Focused("Note text") {
		t.Fatal("Find changed read focus")
	}
	click("Note text")
	click("Undo")
	if strings.Count(d.Text, "river") != 2 {
		t.Fatal(d.Text)
	}
}

func TestMobileSheets(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 390, 740)
	click("Groceries")
	d := a.active.Peek()
	sheet := func(name string) { click(name); tt.Advance(time.Second) }
	sheet("More")
	mobileFrame(t, tt, "actions")
	sheet("Pin note")
	if !d.Pinned {
		t.Fatal("not pinned")
	}
	sheet("More")
	click("Rename")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("Lunch")
	sheet("Save name")
	if d.title() != "Lunch" {
		t.Fatal(d.title())
	}
	sheet("More")
	sheet("Move to Trash")
	if !d.Trash || a.active.Peek() != nil {
		t.Fatal("note still open")
	}
	tt.Advance(10 * time.Second)
	sheet("Trash")
	click("Restore")
	if d.Trash {
		t.Fatal("restore failed")
	}
	sheet("Close sheet")
	click("Lunch")
	if a.active.Peek() != d {
		t.Fatal("restored the wrong note")
	}
}

func TestMobileStorage(t *testing.T) {
	dir := t.TempDir()
	s := &mobileStore{dir: dir}
	a := newMobileApp()
	original := "日曜日\r\nMonday"
	f, err := textfile.Decode([]byte(original))
	if err != nil {
		t.Fatal(err)
	}
	a.importCopy("week.txt", f)
	first := a.active.Peek()
	first.Pinned = true
	first.editor.code.Select(0, 3)
	a.capture()
	old := a.snapshot()
	if err = s.save(1, old); err != nil {
		t.Fatal(err)
	}
	a.importCopy("week.txt", f)
	second := a.active.Peek()
	if first.ID == second.ID {
		t.Fatal("duplicate names merged")
	}
	a.trash(second, true)
	a.open(first)
	if err = s.save(3, a.snapshot()); err != nil {
		t.Fatal(err)
	}
	if err = s.save(2, old); err != nil {
		t.Fatal(err)
	}
	data, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	b := newMobileApp()
	b.restore(data)
	restored := b.active.Peek()
	if len(b.notes) != 2 || !b.notes[1].Trash || restored == nil || !restored.Pinned || restored.editor.code.Cursor() != 3 {
		t.Fatalf("restore: %+v", data)
	}
	out, err := textfile.Encode(restored.editor.content())
	if err != nil || string(out) != original {
		t.Fatalf("encoded %q: %v", out, err)
	}
	b.remove(b.notes[1])
	if err = s.save(4, b.snapshot()); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, second.Body+".txt")); !os.IsNotExist(err) {
		t.Fatal("deleted body remains")
	}
	if err = os.WriteFile(filepath.Join(dir, "index.json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.load(); err == nil {
		t.Fatal("silently reset damaged library")
	}
}

func TestMobileCheckpoint(t *testing.T) {
	a := newMobileApp()
	tt, click := mobileTest(t, a, 390, 680)
	click("New note")
	// Deliver worker completions explicitly to exercise typing while a save finishes.
	posted := make(chan func(), 4)
	a.post = func(fn func()) { posted <- fn }
	finish := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
			tt.Frame()
		case <-time.After(5 * time.Second):
			t.Fatal("checkpoint did not complete")
		}
	}
	dir := t.TempDir()
	a.store = &mobileStore{dir: dir}
	tt.Type("first")
	tt.Advance(time.Second)
	tt.Type(" second")
	finish()
	if a.saved.Peek() == "Saved on device" {
		t.Fatal("old save acknowledged a newer revision")
	}
	tt.Advance(time.Second)
	finish()
	if a.saved.Peek() != "Saved on device" {
		t.Fatal(a.saved.Peek())
	}
	// A file in place of the directory simulates unavailable storage.
	a.store.dir = filepath.Join(dir, "index.json")
	tt.Type(" third")
	tt.Advance(time.Second)
	finish()
	if !a.failed.Peek() {
		t.Fatal("missing retry after failed save")
	}
	a.store.dir = dir
	click("Retry")
	finish()
	data, err := (&mobileStore{dir: dir}).load()
	if err != nil {
		t.Fatal(err)
	}
	b := newMobileApp()
	b.restore(data)
	d := b.active.Peek()
	if d == nil || d.Text != "first second third" || d.editor.code.Cursor() != len(d.Text) {
		t.Fatalf("failed to restore: %+v", data)
	}
}

func TestMobileFailedCommit(t *testing.T) {
	dir := t.TempDir()
	s := &mobileStore{dir: dir}
	a := mobileSample()
	before := a.snapshot()
	if err := s.save(1, before); err != nil {
		t.Fatal(err)
	}
	// JSON rejects a non-finite scroll position after the body is staged.
	d := a.notes[0]
	d.Text, d.Body, d.Scroll = "new", newID(), math.NaN()
	if err := s.save(2, a.snapshot()); err == nil {
		t.Fatal("accepted an invalid index")
	}
	if _, err := os.Stat(filepath.Join(dir, d.Body+".txt")); !os.IsNotExist(err) {
		t.Fatal("uncommitted text remained on disk")
	}
	after, err := (&mobileStore{dir: dir}).load()
	if err != nil || after.Notes[0].Text != before.Notes[0].Text {
		t.Fatalf("failed write affected previous revision: %v", err)
	}
}

func TestMobileSearchAndMarkdown(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 390, 740)
	click("Search notes")
	tt.Type("jasmine")
	tt.Frame()
	if !tt.HasText("Groceries") || tt.HasText("Reading list") {
		t.Fatal(tt.Texts())
	}
	click("Groceries")
	click("Back to Notes")
	if a.search.Peek() != "jasmine" {
		t.Fatal("search lost")
	}
	click("Clear search")
	text := "# First\n\nA paragraph\n\n## Second\n\nMore text"
	a.importCopy("example.md", textfile.File{Text: text, Encoding: "utf-8", EOL: "lf"})
	tt.Frame()
	tt.Frame()
	d := a.active.Peek()
	if !d.editor.liveOn() {
		t.Fatal("Markdown preview off")
	}
	click("More")
	tt.Advance(time.Second)
	click("Headings")
	click("Second")
	tt.Advance(time.Second)
	if d.editor.code.CursorPos().Line != 4 {
		t.Fatal("wrong heading")
	}
	click("Paper")
	if d.editor.liveOn() {
		t.Fatal("Paper kept Markdown rendering")
	}
	click("Paper")
	if !d.editor.liveOn() || d.Text != text {
		t.Fatal("source or preview lost")
	}
}

func TestMobileLargeType(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 320, 568)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{TextScale: 2, ReduceMotion: true})
	tt.Frame()
	mobileFrame(t, tt, "large-list")
	click("Hội An weekend.md")
	mobileFrame(t, tt, "large")
	for _, key := range []string{"Find", "Paper", "New note"} {
		r, ok := tt.Find(key)
		if !ok || r.X < 0 || r.X+r.W > 320 || r.W < 48 || r.H < 48 {
			t.Errorf("%s inaccessible at large type: %v", key, r)
		}
	}
}
