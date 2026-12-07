package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// file is a document's content: its text and the encoding and line endings
// it is saved in. Text always breaks lines with "\n"; the line ending is
// put in when the file is written and found when it is read.
type file struct {
	Text     string
	Encoding string // an id of encodings
	EOL      string // an id of lineEndings
}

// readFile decodes the bytes of a file, detecting its encoding and line
// ending.
func readFile(b []byte) (file, error) {
	return readFileAs(b, detectEncoding(b))
}

// readFileAs decodes the bytes of a file with the encoding id, detecting
// its line ending.
func readFileAs(b []byte, id string) (file, error) {
	text, err := decodeText(b, id)
	eol, _ := detectLineEnding(text)
	return file{Text: normalizeLineEndings(text), Encoding: id, EOL: eol}, err
}

// writeFile encodes f as the bytes of a file.
func writeFile(f file) ([]byte, error) {
	return encodeText(applyLineEnding(f.Text, f.EOL), f.Encoding)
}

// stamp is what a file was when it was last read or written: its
// modification time and size, which change when another program writes it.
type stamp struct {
	Mod  int64 `json:"mod"`
	Size int64 `json:"size"`
}

func stampOf(info fs.FileInfo) stamp { return stamp{info.ModTime().UnixNano(), info.Size()} }

// loadFile reads the file at path, decoded with the encoding id, or with
// the one it detects when id is "".
func loadFile(path, id string) (file, stamp, error) {
	h, err := os.Open(path)
	if err != nil {
		return file{}, stamp{}, err
	}
	defer h.Close()
	info, err := h.Stat()
	if err != nil {
		return file{}, stamp{}, err
	}
	if !info.Mode().IsRegular() {
		return file{}, stamp{}, fmt.Errorf("%s is not a file", filepath.Base(path))
	}
	b, err := io.ReadAll(h)
	if err != nil {
		return file{}, stamp{}, err
	}
	if id == "" {
		id = detectEncoding(b)
	}
	f, err := readFileAs(b, id)
	return f, stampOf(info), err
}

// storeFile writes f to the file at path. It writes in place, as Notepad
// and Notepad++ do, which keeps the file's permissions, owner, links and
// other metadata; the session keeps the text until the save succeeds.
func storeFile(path string, f file) (stamp, error) {
	b, err := writeFile(f)
	if err != nil {
		return stamp{}, err
	}
	h, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return stamp{}, err
	}
	_, err = h.Write(b)
	if err == nil {
		err = h.Sync()
	}
	if cerr := h.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return stamp{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return stamp{}, err
	}
	return stampOf(info), nil
}

// changedOnDisk reports whether the file at path is no longer what st
// says it was. A file that is gone is not: saving writes it again.
func changedOnDisk(path string, st stamp) bool {
	info, err := os.Stat(path)
	return err == nil && st != (stamp{}) && stampOf(info) != st
}

// newID returns a random id for a tab, which names its backup.
func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// note is the document of a tab: its file, its text and the editor that
// edits it, with the tab's find panel and preview. Main thread only.
type note struct {
	ws   *workspace // the workspace that shows it; nil in tests
	id   string     // stable id, which names its backup in the session
	path string     // the file, "" for an untitled document
	name string     // the name of an untitled document, as "Untitled 2"

	text       string // the editor's text
	encoding   string // the encoding it is saved in, an id of encodings
	lineEnding string // the line ending it is saved with, an id of lineEndings
	rev        uint64 // counts changes of text, for the session's backups

	saved    file  // what the file has, as last read or written
	stamp    stamp // the file's, as last read or written
	edited   bool  // the content differs from saved
	conflict bool  // another program changed the file while it had unsaved changes
	missing  bool  // the file was deleted
	closing  bool  // asking whether to save before the tab closes
	saving   bool  // a save is under way

	code   *editor.State
	chordK bool   // Ctrl+K was pressed: the next key ends a chord
	seen   uint64 // the buffer's version text was taken from
	shown  string // the path the highlighting was chosen for

	find findPanel // the Find and Replace panel

	preview bool                // the Markdown preview shows
	split   *ui.Signal[float32] // the editor's share of the width, in percent
	md      markdown.Options

	// ver counts the changes of what the window shows of n: its name, its
	// text, whether it is edited, its encoding and line ending, its preview.
	// The bindings showing them read it (touchView).
	ver *ui.Signal[uint64]
}

// newNote returns the note of a file read from path, or of an untitled
// document when path is "".
func newNote(path string, f file, st stamp) *note {
	n := &note{id: newID(), path: path, saved: f, stamp: st, preview: isMarkdown(path),
		split: ui.NewSignal[float32](50), ver: ui.NewSignal[uint64](0)}
	n.text, n.encoding, n.lineEnding = f.Text, f.Encoding, f.EOL
	n.code = newEditor(f.Text)
	n.seen = n.code.Buffer.Version()
	n.code.RenderFindBar = n.renderFindBar
	n.find = newFindPanel()
	return n
}

// inc is the next count of a version signal.
func inc(v uint64) uint64 { return v + 1 }

// touchView shows the changes of n: its tab, the window's title and the
// status bar follow.
func (n *note) touchView() {
	n.ver.Update(inc)
	n.ws.invalidate()
}

// untitledFile is the content of a new document.
func untitledFile() file { return file{Encoding: defaultEncoding, EOL: defaultLineEnding()} }

// content is what saving n writes.
func (n *note) content() file { return file{Text: n.text, Encoding: n.encoding, EOL: n.lineEnding} }

// title is the name the tab and the window show.
func (n *note) title() string {
	if n.path != "" {
		return filepath.Base(n.path)
	}
	return n.name
}

// updateEdited compares the content with what the file has, so that
// undoing back to it leaves n unedited.
func (n *note) updateEdited() { n.edited = n.content() != n.saved }

// load makes f, read from n's file, the content, as reverting does.
func (n *note) load(f file, st stamp) {
	n.setText(f.Text)
	n.encoding, n.lineEnding = f.Encoding, f.EOL
	n.saved, n.stamp = f, st
	n.conflict, n.missing = false, false
	n.updateEdited()
}

// changed follows a change of n's content made outside the editor.
func (n *note) changed() {
	n.updateEdited()
	syncMenus(n)
	n.ws.touch()
	n.touchView()
}

// setEncoding saves the document in another encoding from now on, which
// edits it.
func (n *note) setEncoding(id string) {
	n.encoding = id
	n.changed()
}

// setLineEnding saves the document with another line ending from now on,
// which edits it. Text is kept with "\n" breaks, so nothing else changes.
func (n *note) setLineEnding(id string) {
	n.lineEnding = id
	n.changed()
}

// reopenWithEncoding reads the document's file again, decoded with another
// encoding, dropping unsaved changes.
func (n *note) reopenWithEncoding(id string) {
	if n.path == "" {
		return
	}
	f, st, err := loadFile(n.path, id)
	if err != nil {
		log.Println("reopen with encoding:", err)
		n.ws.showError(fmt.Sprintf("“%s” could not be read as %s.", n.title(), encodingByID(id).Label), err)
		return
	}
	n.load(f, st)
	n.changed()
}

// togglePreview shows or hides the Markdown preview of n.
func (n *note) togglePreview() {
	n.preview = !n.preview
	syncMenus(n)
	n.ws.touch()
	n.touchView()
}

// view makes the document of the tab shown: the editor, the find panel
// and the status bar, which follow n as it changes.
func (n *note) view() {
	ui.Show(func() bool { n.ver.Get(); return n.conflict }, func() {
		ui.Row().Style(s.Padding(10), s.Gap(8), s.Background(s.Palette.Warning.Alpha(0.15))).Children(func() {
			ui.Text("Another program changed this file. Save to keep your version, or revert.").Style(s.Grow(1))
			ui.Button("Revert").OnClick(func() {
				if n.ws != nil {
					n.ws.revertNow(n)
				}
			})
			ui.PrimaryButton("Save").OnClick(func() {
				if n.ws != nil {
					n.ws.save(n, saveAnyway, nil)
				}
			})
		})
	})
	n.body()
	n.findPanelView()
	muted := s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(s.Padding(4, 10), s.Gap(16)).Children(func() {
		ui.Text(func() string {
			n.ver.Get()
			return fmt.Sprintf("%d characters", utf8.RuneCountInString(n.text))
		}).Style(muted, s.Grow(1))
		ui.Show(func() bool { return len(n.code.Selections()) > 1 }, func() {
			ui.Text(func() string { return fmt.Sprintf("%d selections", len(n.code.Selections())) }).Style(muted)
		})
		ui.Text(func() string { n.ver.Get(); return lineEndingByID(n.lineEnding).Short }).Style(muted)
		ui.Text(func() string { n.ver.Get(); return encodingByID(n.encoding).Label }).Style(muted)
		ui.Text(func() string {
			n.ver.Get()
			switch {
			case n.path == "":
				return "Not saved"
			case n.missing:
				return "Deleted"
			case n.edited:
				return "Edited"
			}
			return "Saved"
		}).Style(muted)
		// The zoom, while it is not 100%: clicking it restores it.
		ui.Show(func() bool { return n.ws != nil && n.ws.group().zoomed() }, func() {
			ui.ButtonBase().Label("Restore default zoom").Tooltip("Restore default zoom (Ctrl+0)").
				Children(func() {
					ui.Text(func() string {
						n.ws.group().ver.Get()
						return fmt.Sprintf("%d%%", n.ws.zoomPercent())
					}).Style(muted)
				}).
				OnClick(func() { n.ws.resetZoom() })
		})
	})
}
