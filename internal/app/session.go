package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"notepad/internal/textfile"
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
	Stamp       textfile.Stamp `json:"stamp"`
	Preview     bool           `json:"preview,omitempty"`
	Paper       bool           `json:"paper,omitempty"`
	Backgrounds backgroundSet  `json:"backgrounds,omitzero"`
	// The live preview's folds: peak hours details shown, subscription
	// summaries hidden.
	PeakDetails       bool `json:"peakDetails,omitempty"`
	HideSubscriptions bool `json:"hideSubscriptionSummary,omitempty"`
	ShowDoneTasks     bool `json:"showCompletedTasks,omitempty"`
}

// sessionWindow is a window as the session keeps it: its tabs, the one it
// shows, and where it was.
type sessionWindow struct {
	Active int          `json:"active"`
	Tabs   []sessionTab `json:"tabs"`
	// Places is where the window was on each set of displays, the last
	// first. Bounds is that last one, which sessions of 1.7.1 and before
	// have alone.
	Places []place         `json:"places,omitempty"`
	Bounds *mygo.Rectangle `json:"bounds,omitempty"`
	// Sticky tells that it was a sticky note, Pinned that it stayed above
	// other windows.
	Sticky bool `json:"sticky,omitempty"`
	Pinned bool `json:"pinned,omitempty"`
	// Color is the color of the note, "" for the theme's.
	Color string `json:"color,omitempty"`
	// Window tells workspaces that share a window: they have the same
	// number, 0 for one alone in its own. Front marks the one it shows.
	Window int  `json:"window,omitempty"`
	Front  bool `json:"front,omitempty"`
	// Draft is the number of a workspace without a folder in its name.
	Draft int `json:"draft,omitempty"`
	// Folder is the folder open in the window, Explorer whether the window
	// shows it, and ExplorerWidth how wide, absent for the first width.
	Folder        string  `json:"folder,omitempty"`
	Explorer      bool    `json:"explorer,omitempty"`
	ExplorerWidth float32 `json:"explorerWidth,omitempty"`
}

type sessionData struct {
	Reminders reminderHistory `json:"reminders,omitempty"`
	Version   int             `json:"version"`
	Windows   []sessionWindow `json:"windows,omitempty"`
	// Active and Tabs are the one window of version 1.
	Active int          `json:"active,omitempty"`
	Tabs   []sessionTab `json:"tabs,omitempty"`
	// Keep normal settings at the top level for older sessions. An absent
	// sticky appearance means both window types had the same settings.
	editorAppearance
	StickyAppearance *editorAppearance `json:"stickyAppearance,omitempty"`
	Backgrounds      backgroundSet     `json:"backgrounds,omitzero"`
	RecentCommands   recentCommands    `json:"recentCommands,omitzero"`
	// WordWrap is View > Word Wrap, absent until it is first toggled.
	WordWrap *bool `json:"wordWrap,omitempty"`
	// Outline is View > Outline, absent until it is first toggled, and
	// OutlineWidth its width, absent while it is the first one.
	Outline      *bool   `json:"outline,omitempty"`
	OutlineWidth float32 `json:"outlineWidth,omitempty"`
	// NewNoteMode is File > New Note Mode, absent for plain text.
	NewNoteMode string `json:"newNoteMode,omitempty"`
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
	over    map[string]bool   // the saves that ended, whose file of saving is still to remove (recover.go)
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

func newSession(dir string) *session {
	return &session{dir: dir, written: map[string]uint64{}, over: map[string]bool{}}
}

func (s *session) backupDir() string           { return filepath.Join(s.dir, "backup") }
func (s *session) backupPath(id string) string { return filepath.Join(s.backupDir(), id+".txt") }

// store writes snapshot seq of the session, unless a later one was
// written already: the backups whose text changed, the list of tabs, and
// it removes the backups no tab has any more, of those this run wrote or
// restored: any other may be the only copy of its text (recover.go). It
// fails when the tabs are not all kept.
func (s *session) store(seq uint64, d sessionData, texts map[string]backup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq <= s.seq {
		return nil
	}
	s.seq = seq
	for id := range s.over {
		if err := os.Remove(filepath.Join(s.savingDir(), id+".txt")); err == nil || errors.Is(err, fs.ErrNotExist) {
			delete(s.over, id)
		}
	}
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
		err = writeAtomic(s.listPath(), js)
	}
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	entries, _ := os.ReadDir(s.backupDir())
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".txt")
		_, kept := texts[id]
		if _, ours := s.written[id]; ok && (kept || !ours) {
			continue
		}
		if err := os.Remove(filepath.Join(s.backupDir(), e.Name())); err != nil {
			log.Println("session:", err) // it goes next time
			continue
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

// ---- The session of the windows ----

// touch tells that the session changed: it is written a moment later.
// Before a window shows, nothing is: its first build touches it.
func (w *workspace) touch() {
	if w != nil {
		w.group().touch()
	}
}

func (g *group) touch() {
	if g.session == nil || g.queued || !slices.ContainsFunc(g.windows, func(w *workspace) bool { return w.win != nil }) {
		return
	}
	g.queued = true
	time.AfterFunc(sessionDelay, func() { mygo.RunOnMain(g.saveSession) })
}

func (a editorAppearance) forSession() editorAppearance {
	if a.Paper == defaultPaper() {
		a.Paper = paperStyle{}
	}
	return a
}

func (a editorAppearance) normalized() editorAppearance {
	a.Paper = a.Paper.normalized()
	if a.FontSize != 0 {
		a.FontSize = min(max(a.FontSize, minTextSize), maxTextSize)
	}
	return a
}

// snapshot is the session as the windows are now.
func (g *group) snapshot() (sessionData, map[string]backup) {
	d := sessionData{Version: 2, RecentCommands: g.recentCommands, Reminders: maps.Clone(g.reminderHistory)}
	// Preserve the legacy representation until a valid settings file exists.
	if g.prefs == nil || g.prefs.problem[0] != "" {
		d.editorAppearance, d.WordWrap, d.Outline, d.NewNoteMode = g.normal.forSession(), g.wrap, g.outline, g.newMode
		d.Backgrounds = g.backgrounds
		if g.sticky != g.normal {
			sticky := g.sticky.forSession()
			d.StickyAppearance = &sticky
		}
		if wd := g.outlineWidth.Peek(); wd != outlineWidth {
			d.OutlineWidth = wd
		}
	}
	texts := map[string]backup{}
	frames := g.frames()
	for _, w := range g.windows {
		sw := sessionWindow{Sticky: w.sticky, Pinned: w.pinned, Color: w.color}
		if w.shared() {
			sw.Window, sw.Front = slices.Index(frames, w.frame)+1, w.fronts()
			if w.explorer().root == "" {
				sw.Draft = w.draftNumber()
			}
		}
		w.explorer().keep(&sw)
		for i, n := range w.notes {
			if n.path == "" && n.code.Buffer.Len() == 0 && !n.paper && n.backgrounds == (backgroundSet{}) {
				continue // an empty untitled tab has nothing to keep
			}
			if i == w.cur {
				sw.Active = len(sw.Tabs)
			}
			sw.Tabs = append(sw.Tabs, sessionTab{
				ID: n.id, Path: n.path, Name: n.name,
				Encoding: n.encoding, EOL: n.lineEnding, SavedEncoding: n.saved.Encoding,
				Edited: n.edited, Stamp: n.stamp, Preview: n.preview, Paper: n.paper,
				Backgrounds: n.backgrounds, PeakDetails: n.peakDetails, HideSubscriptions: n.subSummaryHidden, ShowDoneTasks: n.showDoneTasks,
			})
			if n.edited {
				texts[n.id] = backup{n.rev, n.text()}
			}
		}
		if len(sw.Tabs) == 0 && sw.Folder == "" {
			continue
		}
		w.keepPlace()
		if len(w.places) > 0 {
			sw.Places = slices.Clone(w.places) // written on a goroutine
			sw.Bounds = &sw.Places[0].Bounds
		}
		d.Windows = append(d.Windows, sw)
	}
	return d, texts
}

// saveSession writes the session on a goroutine.
func (g *group) saveSession() {
	g.queued = false
	if g.session == nil {
		return
	}
	g.saveOptions()
	d, texts := g.snapshot()
	g.seq++
	seq := g.seq
	go func() {
		if err := g.session.store(seq, d, texts); err != nil {
			log.Println("session:", err)
		}
	}()
}

// saveSessionNow writes the session before the app quits.
func (w *workspace) saveSessionNow() error { return w.group().saveSessionNow() }

func (g *group) saveSessionNow() error {
	if g.session == nil {
		return errors.New("NotepadGo has no folder to keep its tabs in")
	}
	g.saveOptions()
	d, texts := g.snapshot()
	g.seq++
	err := g.session.store(g.seq, d, texts)
	if err != nil {
		log.Println("session:", err)
	}
	return err
}

// keep lets the last window close, which quits, once the session keeps
// its tabs; when it can't keep their unsaved changes, the user is asked
// first.
func (g *group) keep(e *mygo.CloseEvent, w *workspace) {
	err := g.saveSessionNow()
	if err == nil || g.discard || !g.anyEdited() {
		return
	}
	e.PreventDefault()
	go func() {
		if g.askQuitAnyway(w.win, err) {
			w.later(func() {
				g.discard = true
				w.win.Close()
			})
		}
	}()
}

// beforeQuit keeps the tabs of every window as the app quits; when the
// session can't keep their unsaved changes, the user is asked first.
func (g *group) beforeQuit(e *mygo.QuitEvent) {
	err := g.saveSessionNow()
	if err == nil || g.discard || e.SessionEnding || !g.anyEdited() {
		g.quitting = true
		if g.reminders != nil {
			g.resetReminderTimer()
		}
		return
	}
	e.PreventDefault()
	var parent *mygo.Window
	if w := g.target(); w != nil {
		parent = w.win
	}
	go func() {
		if g.askQuitAnyway(parent, err) {
			mygo.RunOnMain(func() {
				g.discard = true
				mygo.App.Quit()
			})
		}
	}()
}

// askQuitAnyway asks whether to quit though the session could not keep
// the unsaved changes, for err. It runs on a goroutine.
func (g *group) askQuitAnyway(parent *mygo.Window, err error) bool {
	r, derr := messageDialog(mygo.MessageOptions{
		Parent: parent, Type: mygo.MessageWarning, Buttons: []string{"Quit Anyway", "Cancel"}, CancelButton: 1,
		Message: "Your unsaved changes could not be kept for the next launch.",
		Detail:  err.Error() + "\n\nSave them before quitting, or quit and lose them.",
	})
	return derr == nil && r.Button == 0
}

// restore opens the windows of the session again: the first in w, the
// others in workspaces of its group, whose windows are made after.
func (w *workspace) restore() {
	g := w.group()
	if g.session == nil {
		return
	}
	d, recovered := g.session.load()
	recovered.cut = g.session.resume(&d)
	g.recovered = recovered
	g.normal = d.editorAppearance.normalized()
	g.recentCommands = d.RecentCommands
	g.reminderHistory = d.Reminders
	g.sticky = g.normal
	if d.StickyAppearance != nil {
		g.sticky = d.StickyAppearance.normalized()
	}
	g.backgrounds = d.Backgrounds.normalized()
	// Older sessions kept the picture alongside the paper style.
	if g.backgrounds.Paper == nil {
		b := g.normal.Paper.Background
		if b.Path == "" {
			b = g.sticky.Paper.Background
		}
		if b.Path != "" {
			g.backgrounds.Paper = &b
		}
	}
	g.normal.Paper.Background, g.sticky.Paper.Background = background{}, background{}
	g.wrap = d.WordWrap
	g.outline = d.Outline
	if d.NewNoteMode == modeMarkdown || d.NewNoteMode == modePaper {
		g.newMode = d.NewNoteMode
	}
	if d.OutlineWidth != 0 {
		g.outlineWidth.Set(min(max(d.OutlineWidth, outlineMinWidth), outlineMaxWidth))
	}
	frames := map[int]*frame{}
	for i, sw := range d.Windows {
		dst := w
		if i > 0 {
			dst = g.newWorkspace()
		}
		if sw.Window != 0 && !sw.Sticky {
			if f := frames[sw.Window]; f != nil {
				dst.frame = f
			}
			frames[sw.Window] = dst.frame
			if sw.Front {
				dst.showing = dst
			}
		}
		dst.draft = max(sw.Draft, 0)
		dst.places = sw.Places
		if len(dst.places) == 0 && sw.Bounds != nil {
			dst.places = []place{{Bounds: *sw.Bounds}}
		}
		dst.sticky, dst.pinned = sw.Sticky, sw.Pinned
		if _, ok := noteColorByID(sw.Color); ok {
			dst.color = sw.Color
		}
		for j, t := range sw.Tabs {
			if t.Path != "" {
				if _, n := g.find(t.Path); n != nil {
					continue
				}
			}
			if n := dst.restoreTab(t); n != nil {
				n.ws = dst
				dst.notes = append(dst.notes, n)
				if j == sw.Active {
					dst.cur = len(dst.notes) - 1
				}
			}
		}
		dst.explorer().restore(sw)
		if sw.Folder != "" && len(dst.notes) == 0 {
			dst.newTab() // the folder is all it had
		}
		if dst != w && len(dst.notes) == 0 {
			g.windows = slices.DeleteFunc(g.windows, func(o *workspace) bool { return o == dst })
		}
	}
	g.recoverStrays()
}

// restoreTab returns the note of a tab of the session, or nil when it
// has nothing to show: an untitled tab whose backup is gone, or a file
// that is gone and had no unsaved changes.
func (w *workspace) restoreTab(t sessionTab) *note {
	if t.ID == "" {
		return nil
	}
	s := w.group().session
	// The list can be older than the backups: a tab it has as saved may have
	// unsaved changes too.
	b, err := os.ReadFile(s.backupPath(t.ID))
	text, hasText := string(b), err == nil
	apart := err != nil && !errors.Is(err, fs.ErrNotExist) // the backup stays apart from the tab
	var n *note
	if t.Path == "" {
		if !hasText && (t.Edited || !t.Paper && t.Backgrounds == (backgroundSet{})) {
			return nil
		}
		n = newNote("", untitledFile(), textfile.Stamp{})
		n.name = t.Name
		if n.name == "" || w.group().untitledTaken(t.Name) {
			n.name = w.untitledName()
		}
	} else {
		f, st, err := textfile.Load(t.Path, t.SavedEncoding)
		switch {
		case err == nil:
			if hasText && !t.Edited {
				if text == f.Text { // saved since
					s.wrote(t.ID, 0)
					hasText = false
				} else if !newer(s.backupPath(t.ID), t.Path) {
					// The file was saved after it: it is no change of the
					// file as it is now, and opens in a tab of its own.
					hasText, apart = false, true
				}
			}
			n = newNote(t.Path, f, st)
			if hasText && st != t.Stamp {
				// What the file had when the changes were kept is gone:
				// Merge can only mark where the two differ.
				n.conflict, n.disk, n.diskStamp, n.baseLost = true, f, st, true
			}
		case hasText:
			// The file is gone or can't be read: the text stays, unsaved.
			n = newNote(t.Path, textfile.File{Encoding: textfile.EncodingByID(t.SavedEncoding).ID, EOL: textfile.LineEndingByID(t.EOL).ID}, t.Stamp)
			n.missing = errors.Is(err, fs.ErrNotExist)
		default:
			return nil
		}
	}
	if !apart {
		n.id = t.ID
	}
	n.preview = t.Preview
	n.paper = t.Paper
	n.peakDetails, n.subSummaryHidden, n.showDoneTasks = t.PeakDetails, t.HideSubscriptions, t.ShowDoneTasks
	n.backgrounds = t.Backgrounds.normalized()
	if hasText {
		n.setText(text)
		n.encoding, n.lineEnding = textfile.EncodingByID(t.Encoding).ID, textfile.LineEndingByID(t.EOL).ID
		s.wrote(n.id, n.rev)
	}
	n.updateEdited()
	return n
}
