package app

import (
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"notepad/internal/documents"
	"notepad/internal/textfile"
)

type mobileNote struct {
	mobileRecord
	editor   *note           // allocated on first open, retains undo independently
	original *mobileOriginal // session only, never stored or restored from a backup
}

func (d *mobileNote) title() string {
	if d.Name != "" {
		return d.Name
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(d.Text), "\n"); line != "" {
		return mobileExcerpt(line)
	}
	return "Untitled"
}

func mobileExcerpt(s string) string {
	for i := range s {
		if i >= 180 {
			return s[:i] + "…"
		}
	}
	return s
}

type mobileApp struct {
	ws         *workspace
	store      *mobileStore
	notes      []*mobileNote
	active     *ui.Signal[*mobileNote]
	list       *ui.Signal[uint64]
	search     *ui.Signal[string]
	saved      *ui.Signal[string]
	failed     *ui.Signal[bool]
	loading    *ui.Signal[string]
	picker     *ui.Signal[bool]
	focusNew   bool
	draft      *mobileNote
	imported   *mobileNote
	revision   uint64
	cancelSave func()
	after      func(time.Duration, func()) func()
	post       func(func())
	toast      func(string)
	incoming   []string
	pending    bool
	inboxFiles []string
	backup     *mobileBackupController
}

func newMobileApp() *mobileApp {
	w := newGroup(nil).newWorkspace()
	w.appearance().FontSize = 17
	return &mobileApp{ws: w, active: ui.NewSignal[*mobileNote](nil), list: ui.NewSignal[uint64](0),
		search: ui.NewSignal(""), saved: ui.NewSignal("Saved on device"), failed: ui.NewSignal(false),
		loading: ui.NewSignal(""), picker: ui.NewSignal(false)}
}

func runMobile() {
	var app *mobileApp
	var paths []string
	if runtime.GOOS == "ios" {
		mygo.App.OnOpenFile(func(path string) {
			if app == nil {
				paths = append(paths, path)
				return
			}
			app.incoming = append(app.incoming, path)
			app.receive()
		})
	}
	mygo.App.WhenReady(func() {
		a := newMobileApp()
		app, a.incoming = a, paths
		if runtime.GOOS == "android" {
			a.pending = true // Include the launch intent, before the listener was installed.
			documents.OnPending(func() { a.pending = true; a.receive() })
		} else if runtime.GOOS == "ios" {
			a.pending = true
			mygo.Power.OnResume(func() { a.pending = true; a.receive() })
		}
		a.loading.Set("Opening notes…")
		a.ws.win = mygo.NewWindow(mygo.WindowOptions{Title: appName, Content: ui.View(a.view)})
		mygo.SystemBars.SetStyle(mygo.BarStyleAuto)
		a.load()
		mygo.Power.OnSuspend(func() {
			if a.loading.Peek() == "" && a.post != nil {
				a.checkpoint()
			}
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *mobileApp) load() {
	a.loading.Set("Opening notes…")
	root, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		a.loading.Set("Couldn’t access storage. Your notes haven’t been changed.")
		return
	}
	store := &mobileStore{dir: filepath.Join(root, "Notes")}
	go func() {
		data, err := store.load()
		a.ws.later(func() {
			if err != nil {
				log.Println("open mobile notes:", err)
				a.loading.Set("Couldn’t read your notes. Your library hasn’t been changed.")
				return
			}
			a.store = store
			a.restore(data)
			a.loading.Set("")
			a.receive()
		})
	}()
}

func (a *mobileApp) restore(data mobileSnapshot) {
	var active *mobileNote
	for _, r := range data.Notes {
		d := &mobileNote{mobileRecord: r}
		a.notes = append(a.notes, d)
		if d.ID == data.Active && !d.Trash {
			active = d
		}
	}
	if active != nil {
		a.mount(active, false)
	}
	if active == nil && data.Active != "" && a.toast != nil {
		a.toast("Last note unavailable. Showing Notes.")
	}
}

func (a *mobileApp) mount(d *mobileNote, typing bool) {
	if d != nil && d.editor == nil {
		n := newNote("", textfile.File{Text: d.Text, Encoding: d.Encoding, EOL: d.EOL}, textfile.Stamp{})
		n.ws, n.id, n.name, n.paper, n.preview = a.ws, d.ID, d.Name, d.Paper, d.Preview
		n.code.Select(d.Anchor, d.Head)
		n.code.SetScrollY(max(0, d.Scroll))
		d.editor = n
	}
	a.focusNew = typing
	a.active.Set(d)
}

func (a *mobileApp) open(d *mobileNote) {
	if a.active.Peek() == d {
		return
	}
	a.capture()
	a.draft = nil
	a.mount(d, false)
	a.checkpoint()
}

func (a *mobileApp) create() {
	a.capture()
	a.draft = &mobileNote{mobileRecord: mobileRecord{ID: newID(), Encoding: textfile.DefaultEncoding, EOL: "lf"}}
	a.mount(a.draft, true)
	a.checkpoint()
}

// Untouched blank notes don't enter the library. Once typed, even an
// intentionally emptied note (including its undo stack) belongs to it.
func (a *mobileApp) keep(d *mobileNote) {
	if d == a.draft {
		d.Body = newID()
		d.Modified = time.Now()
		a.notes = append(a.notes, d)
		a.draft = nil
	}
	a.list.Update(inc)
}

func (a *mobileApp) edited(d *mobileNote) {
	if !d.editor.syncText() {
		return
	}
	d.Body, d.Text, d.Modified = newID(), d.editor.text, time.Now()
	a.keep(d)
	a.queue()
}

func (a *mobileApp) capture() {
	if d := a.active.Peek(); d != nil {
		a.edited(d)
		sel := d.editor.code.Selection()
		d.Anchor, d.Head, d.Scroll = sel.Anchor, sel.Head, d.editor.code.ScrollY()
	}
}

func (a *mobileApp) snapshot() mobileSnapshot {
	data := mobileSnapshot{Version: 1}
	if d := a.active.Peek(); d != nil && d != a.draft && !d.Trash {
		data.Active = d.ID
	}
	for _, d := range a.notes {
		data.Notes = append(data.Notes, d.mobileRecord)
	}
	return data
}

// Limit the delay even while typing continuously. An older completion
// cannot mark text typed after its snapshot as saved.
func (a *mobileApp) queue() {
	if a.store == nil {
		return
	}
	a.revision++
	if !a.failed.Peek() {
		a.saved.Set("")
	}
	if a.cancelSave == nil {
		a.cancelSave = a.after(450*time.Millisecond, func() { a.cancelSave = nil; a.checkpoint() })
	}
}

func (a *mobileApp) checkpoint() {
	if a.store == nil {
		return
	}
	a.capture()
	if a.cancelSave != nil {
		a.cancelSave()
		a.cancelSave = nil
	}
	a.revision++
	seq, data := a.revision, a.snapshot()
	if !a.failed.Peek() {
		a.saved.Set("")
	}
	a.after(300*time.Millisecond, func() {
		if seq == a.revision && a.saved.Peek() == "" {
			a.saved.Set("Saving…")
		}
	})
	store, post, inbox := a.store, a.post, a.inboxFiles
	go func() {
		err := store.save(seq, data)
		if err == nil {
			removeInboxFiles(inbox)
		}
		post(func() {
			if seq != a.revision {
				return
			}
			a.failed.Set(err != nil)
			if err == nil {
				a.inboxFiles = nil
			}
			a.backupSaved(err)
			if err != nil {
				log.Println("save notes:", err)
				a.saved.Set("Couldn’t save on device")
				return
			}
			a.saved.Set("Saved on device")
			if a.imported != nil {
				a.imported = nil
				a.toast("Imported a copy. The original stays unchanged.")
			}
		})
	}()
}

func (a *mobileApp) trash(d *mobileNote, deleted bool) {
	d.Trash = deleted
	a.list.Update(inc)
	if deleted && a.active.Peek() == d {
		a.open(nil)
	} else {
		a.checkpoint()
	}
}

func (a *mobileApp) remove(d *mobileNote) {
	if !d.Trash {
		return
	}
	a.notes = slices.DeleteFunc(a.notes, func(n *mobileNote) bool { return n == d })
	a.list.Update(inc)
	a.checkpoint()
}

func (d *mobileNote) details() string {
	count := func(n int, unit string) string {
		if n != 1 {
			unit += "s"
		}
		return fmt.Sprintf("%d %s", n, unit)
	}
	return fmt.Sprintf("%s · %s\n%s · %s", textfile.EncodingByID(d.Encoding).Label,
		textfile.LineEndingByID(d.EOL).Short, count(strings.Count(d.Text, "\n")+1, "line"), count(utf8.RuneCountInString(d.Text), "character"))
}
