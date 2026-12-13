package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"notepad/internal/documents"
	"notepad/internal/textfile"
)

func TestMobileShareInboxCommit(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "0123456789abcdef.txt")
	for _, path := range []string{source, filepath.Join(dir, "unrelated.txt")} {
		if err := os.WriteFile(path, []byte("Hội An\r\n朝の散歩"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	notes, files, err := loadInbox(dir)
	if err != nil || len(notes) != 1 || notes[0].Text != "Hội An\n朝の散歩" {
		t.Fatalf("invalid inbox: %v %v", notes, err)
	}
	a := newMobileApp()
	mobileTest(t, a, 390, 780)
	posted := make(chan func(), 1)
	a.post = func(fn func()) { posted <- fn }
	finish := func() {
		select {
		case fn := <-posted:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("missing save callback")
		}
	}
	a.store = &mobileStore{dir: source} // force save failure
	a.acceptInbox(notes, files)
	finish()
	if _, err := os.Stat(source); err != nil || !a.failed.Peek() {
		t.Fatal("removed shared note before a successful save")
	}
	a.store.dir = t.TempDir()
	a.acceptInbox(notes, files)
	finish()
	saved, err := a.store.load()
	if err != nil || len(saved.Notes) != 1 || saved.Notes[0].Text != notes[0].Text {
		t.Fatal("retry lost or duplicated shared note")
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatal("inbox file not acknowledged")
	}
	if _, err := os.Stat(filepath.Join(dir, "unrelated.txt")); err != nil {
		t.Fatal("removed unrelated file")
	}
}

func TestMobileOpenedDocument(t *testing.T) {
	raw := []byte("\xef\xbb\xbfHội An\r\n朝の散歩\r\n")
	doc := documents.Document{Name: "trip.md", Data: raw, Token: "private-write-token"}
	f, orig, err := decodeDocument(&doc)
	if err != nil || orig == nil || orig.digest != documents.Digest(raw) || f.Text != "Hội An\n朝の散歩\n" {
		t.Fatalf("decode = %+v, %+v, %v", f, orig, err)
	}
	if encoded, err := textfile.Encode(f); err != nil || !bytes.Equal(encoded, raw) {
		t.Fatalf("round trip lost BOM or line endings: %q, %v", encoded, err)
	}
	a := newMobileApp()
	a.addDocument(doc.Name, f, orig, false)
	first := a.active.Peek()
	tt, click := mobileTest(t, a, 390, 820)
	click("More")
	tt.Advance(time.Second)
	if _, ok := tt.Find("Share text"); !ok {
		t.Fatal("missing share action")
	}
	click("Save to original")
	if _, ok := tt.Find("Save changes to file"); !ok {
		t.Fatal("missing confirmation")
	}
	click("Cancel")
	tt.Advance(time.Second)
	if a.picker.Peek() || first.original != orig || first.Text != f.Text {
		t.Fatal("cancel changed document")
	}
	a.importCopy(doc.Name, f)
	if a.active.Peek().original != nil || a.active.Peek().ID == first.ID {
		t.Fatal("import inherited file access")
	}
	snapshot := a.snapshot()
	index, err := json.Marshal(snapshot)
	if err != nil || bytes.Contains(index, []byte(doc.Token)) {
		t.Fatal("write capability persisted")
	}
	b := newMobileApp()
	b.restore(snapshot)
	if len(b.notes) != 2 || b.notes[0].original != nil {
		t.Fatal("restored note retained file access")
	}
}

func TestMobileSharedAndReadOnly(t *testing.T) {
	body := "  Hội An\r\n朝の散歩  "
	f, orig, err := decodeDocument(&documents.Document{Text: &body, Token: "ignored"})
	if err != nil || orig != nil || f.Text != "  Hội An\n朝の散歩  " {
		t.Fatalf("shared text = %+v, %v", f, err)
	}
	if _, orig, err := decodeDocument(&documents.Document{Data: []byte{}}); err != nil || orig != nil {
		t.Fatal("empty read-only file should open")
	}
	blank, huge := " \n", strings.Repeat("x", 4<<20+1)
	for _, doc := range []documents.Document{
		{Text: &blank}, {Text: &huge}, {Data: []byte(huge)}, {Data: []byte("bad\x00file")},
	} {
		if _, _, err := decodeDocument(&doc); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
