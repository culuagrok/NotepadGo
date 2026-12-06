package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// The session keeps the tabs of the window, as Notepad++'s session
// snapshot and periodic backup do: the files they show, and the text of
// those with unsaved changes, untitled ones included. It is written a
// moment after each change and when the app quits, which asks nothing:
// the next launch opens the tabs again, still edited. A crash loses at
// most the last moment of typing.
//
// It lives in "Session" in PathUserData: session.json lists the tabs, and
// backup/<id>.txt holds the text of each tab with unsaved changes, as
// UTF-8 with "\n" line breaks.

// sessionDelay is how long after a change the session is written; while
// the user goes on typing, it is written that often.
const sessionDelay = 1500 * time.Millisecond

// sessionTab is a tab as the session keeps it.
type sessionTab struct {
	ID   string `json:"id"`
	Path string `json:"path,omitempty"`
	Name string `json:"name,omitempty"` // an untitled document's
	// Encoding and EOL are what the document is saved with; SavedEncoding
	// is the one its file was read with.
	Encoding      string `json:"encoding"`
	EOL           string `json:"eol"`
	SavedEncoding string `json:"savedEncoding,omitempty"`
	// Edited tells that the backup holds the text, unsaved.
	Edited bool `json:"edited,omitempty"`
	// Stamp is the file's when it was last read or written: a file that
	// changed since, under unsaved changes, comes back in conflict.
	Stamp   stamp `json:"stamp"`
	Preview bool  `json:"preview,omitempty"`
}

type sessionData struct {
	Version int          `json:"version"`
	Active  int          `json:"active"`
	Tabs    []sessionTab `json:"tabs"`
	// FontSize is the size of the text the zoom gives; 0 is the default.
	FontSize float32 `json:"fontSize,omitempty"`
	// WordWrap is View > Word Wrap, absent until it is first toggled.
	WordWrap *bool `json:"wordWrap,omitempty"`
}

// backup is the text of a tab with unsaved changes, and its rev.
type backup struct {
	rev  uint64
	text string
}

// session reads and writes the session's files, from any goroutine.
type session struct {
	dir string

	mu      sync.Mutex
	seq     uint64            // the snapshot last written
	written map[string]uint64 // the rev of each backup written
}

// openSession returns the session of the app, nil when it has no place.
func openSession() *session {
	data, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Println("session:", err)
		return nil
	}
	return newSession(filepath.Join(data, "Session"))
}

func newSession(dir string) *session { return &session{dir: dir, written: map[string]uint64{}} }

func (s *session) backupDir() string           { return filepath.Join(s.dir, "backup") }
func (s *session) backupPath(id string) string { return filepath.Join(s.backupDir(), id+".txt") }

// load reads the session; one never written is empty.
func (s *session) load() (sessionData, error) {
	var d sessionData
	b, err := os.ReadFile(filepath.Join(s.dir, "session.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return d, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &d)
	}
	return d, err
}

// store writes snapshot seq of the session, unless a later one was
// written already: the backups whose text changed, the list of tabs, and
// it removes the backups no tab has any more. It fails when the tabs are
// not all kept.
func (s *session) store(seq uint64, d sessionData, texts map[string]backup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq <= s.seq {
		return nil
	}
	s.seq = seq
	if err := os.MkdirAll(s.backupDir(), 0o700); err != nil {
		return err
	}
	var errs []error
	for id, b := range texts {
		if rev, ok := s.written[id]; ok && rev == b.rev {
			continue
		}
		if err := writeAtomic(s.backupPath(id), []byte(b.text)); err != nil {
			errs = append(errs, err)
			continue
		}
		s.written[id] = b.rev
	}
	js, err := json.MarshalIndent(d, "", "  ")
	if err == nil {
		err = writeAtomic(filepath.Join(s.dir, "session.json"), js)
	}
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	entries, _ := os.ReadDir(s.backupDir())
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".txt")
		if _, kept := texts[id]; ok && kept {
			continue
		}
		if err := os.Remove(filepath.Join(s.backupDir(), e.Name())); err != nil {
			log.Println("session:", err) // it goes next time
		}
		delete(s.written, id)
	}
	return errors.Join(errs...)
}

// wrote records that the backup of id holds rev already.
func (s *session) wrote(id string, rev uint64) {
	s.mu.Lock()
	s.written[id] = rev
	s.mu.Unlock()
}

// writeAtomic writes a file whole or not at all: into a new file next to
// it, which then replaces it.
func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// ---- The workspace's session ----

// touch tells that the session changed: it is written a moment later.
// Before the window shows, nothing is: its first build touches it.
func (w *workspace) touch() {
	if w == nil || w.session == nil || w.win == nil || w.queued {
		return
	}
	w.queued = true
	time.AfterFunc(sessionDelay, func() { mygo.RunOnMain(w.saveSession) })
}

// snapshot is the session as the tabs are now.
func (w *workspace) snapshot() (sessionData, map[string]backup) {
	d := sessionData{Version: 1, FontSize: w.fontSize, WordWrap: w.wrap}
	texts := map[string]backup{}
	for i, n := range w.notes {
		if n.path == "" && n.text == "" {
			continue // an empty untitled tab has nothing to keep
		}
		if i == w.cur {
			d.Active = len(d.Tabs)
		}
		d.Tabs = append(d.Tabs, sessionTab{
			ID: n.id, Path: n.path, Name: n.name,
			Encoding: n.encoding, EOL: n.lineEnding, SavedEncoding: n.saved.Encoding,
			Edited: n.edited, Stamp: n.stamp, Preview: n.preview,
		})
		if n.edited {
			texts[n.id] = backup{n.rev, n.text}
		}
	}
	return d, texts
}

// saveSession writes the session on a goroutine.
func (w *workspace) saveSession() {
	w.queued = false
	if w.session == nil {
		return
	}
	d, texts := w.snapshot()
	w.seq++
	seq := w.seq
	go func() {
		if err := w.session.store(seq, d, texts); err != nil {
			log.Println("session:", err)
		}
	}()
}

// saveSessionNow writes the session before the app quits.
func (w *workspace) saveSessionNow() error {
	if w.session == nil {
		return errors.New("NotepadGo has no folder to keep its tabs in")
	}
	d, texts := w.snapshot()
	w.seq++
	err := w.session.store(w.seq, d, texts)
	if err != nil {
		log.Println("session:", err)
	}
	return err
}

// closing decides whether the window may close, which quits: the session
// keeps the tabs, and when it can't keep their unsaved changes, the user
// is asked first.
func (w *workspace) closing(e *mygo.CloseEvent) {
	err := w.saveSessionNow()
	if err == nil || w.discard || !slices.ContainsFunc(w.notes, func(n *note) bool { return n.edited }) {
		return
	}
	e.PreventDefault()
	go func() {
		r, derr := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: w.win, Type: mygo.MessageWarning, Buttons: []string{"Quit Anyway", "Cancel"}, CancelButton: 1,
			Message: "Your unsaved changes could not be kept for the next launch.",
			Detail:  err.Error() + "\n\nSave them before quitting, or quit and lose them.",
		})
		if derr == nil && r.Button == 0 {
			w.later(func() {
				w.discard = true
				w.win.Close()
			})
		}
	}()
}

// restore opens the tabs of the session again.
func (w *workspace) restore() {
	if w.session == nil {
		return
	}
	d, err := w.session.load()
	if err != nil {
		log.Println("session:", err)
		return
	}
	if d.FontSize != 0 {
		w.fontSize = min(max(d.FontSize, minTextSize), maxTextSize)
	}
	w.wrap = d.WordWrap
	for i, t := range d.Tabs {
		if t.Path != "" && w.openNote(t.Path) != nil {
			continue
		}
		if n := w.restoreTab(t); n != nil {
			n.ws = w
			w.notes = append(w.notes, n)
			if i == d.Active {
				w.cur = len(w.notes) - 1
			}
		}
	}
}

// restoreTab returns the note of a tab of the session, or nil when it
// has nothing to show: an untitled tab whose backup is gone, or a file
// that is gone and had no unsaved changes.
func (w *workspace) restoreTab(t sessionTab) *note {
	if t.ID == "" {
		return nil
	}
	text, hasText := "", false
	if t.Edited {
		if b, err := os.ReadFile(w.session.backupPath(t.ID)); err == nil {
			text, hasText = string(b), true
		}
	}
	var n *note
	if t.Path == "" {
		if !hasText {
			return nil
		}
		n = newNote("", untitledFile(), stamp{})
		n.name = t.Name
		if n.name == "" || slices.ContainsFunc(w.notes, func(o *note) bool { return o.path == "" && o.name == t.Name }) {
			n.name = w.untitledName()
		}
	} else {
		f, st, err := loadFile(t.Path, t.SavedEncoding)
		switch {
		case err == nil:
			n = newNote(t.Path, f, st)
			n.conflict = hasText && st != t.Stamp
		case hasText:
			// The file is gone or can't be read: the text stays, unsaved.
			n = newNote(t.Path, file{Encoding: encodingByID(t.SavedEncoding).ID, EOL: lineEndingByID(t.EOL).ID}, t.Stamp)
			n.missing = errors.Is(err, fs.ErrNotExist)
		default:
			return nil
		}
	}
	n.id = t.ID
	n.preview = t.Preview
	if hasText {
		n.setText(text)
		n.encoding, n.lineEnding = encodingByID(t.Encoding).ID, lineEndingByID(t.EOL).ID
		w.session.wrote(n.id, n.rev)
	}
	n.updateEdited()
	return n
}