package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

// workspace is a set of tabs, one per open document, as Notepad++ shows
// them, and the folder they go with. It has a window to itself, or shares
// one (frame.go); the app's workspaces are a group (windows.go). Its fields
// and methods belong to the main thread;
// dialogs and file I/O run on goroutines, which hand their results back
// with later.
type workspace struct {
	*frame // the window it shows in, and what is the window's own

	runAction  func(string) bool
	chordState pendingKeys
	notes      []*note
	cur        int  // the index of the tab shown
	checking   bool // checkDisk looks at the files of the tabs

	shown  *note // the tab the window last showed
	reveal bool  // scroll the tab shown into view

	g       *group          // the app's workspaces; see group()
	closed  bool            // it is gone, its tabs too
	sticky  bool            // its window is a sticky note (sticky.go)
	normal  *mygo.Rectangle // where it was before it became a sticky note
	home    *frame          // the window it shared before that, nil for none
	opening atomic.Int32    // the files being read to open here
	draft   int             // tells it from others without a folder (draftNumber), 0 before it needs to
	color   string          // the color of its sticky note; "" the theme's

	focusedAt  uint64  // when it was last focused, as its group counts (focus)
	zoomScroll float32 // precise Ctrl+scroll short of a step in this window

	// ver counts the changes of the tabs, which of them shows, and what
	// the window shows of it, for the bindings that show them (redraw).
	ver *ui.Signal[uint64]

	search *notesSearch // Search All Notes; see notesSearch()
	folder *explorer    // its open folder; see explorer()

	editorFocus *ui.Signal[uint64] // counts requests for the editor to take the keyboard
}

// active returns the note of the tab shown.
func (w *workspace) active() *note {
	if w == nil || len(w.notes) == 0 {
		return nil
	}
	return w.notes[max(0, min(w.cur, len(w.notes)-1))]
}

func (w *workspace) indexOf(n *note) int { return slices.Index(w.notes, n) }

// redraw shows the changes of w's tabs.
func (w *workspace) redraw() {
	if w != nil {
		w.ver.Update(inc)
		w.invalidate()
	}
}

// invalidate asks w's window for a frame, for what changed outside its
// handlers, as a menu item's click.
func (w *workspace) invalidate() {
	if w != nil && w.win != nil {
		w.win.Invalidate()
	}
}

// later runs fn on the main thread, from a goroutine, where the window
// shows what it changes.
func (w *workspace) later(fn func()) {
	if w != nil {
		if win := w.win; win != nil {
			win.Update(fn)
			return
		}
	}
	fn()
}

// posting is post, of the view of w, going on once w is in another window
// and the one of that view closed.
func (w *workspace) posting(post func(func())) func(func()) {
	return func(fn func()) {
		if w != nil && w.win != nil {
			w.later(fn)
		} else {
			post(fn)
		}
	}
}

// add shows n in a new tab, chosen, after the others. An untitled tab
// that holds nothing, alone in the window, gives its place to a file
// opened, as in Notepad++.
func (w *workspace) add(n *note, replaceEmpty bool) { w.place(n, replaceEmpty, len(w.notes)) }

// addNext shows n in a new tab, chosen, right after the tab shown, as a
// browser opens a tab from the one shown.
func (w *workspace) addNext(n *note, replaceEmpty bool) {
	at := len(w.notes)
	if len(w.notes) > 0 {
		at = min(w.cur+1, len(w.notes))
	}
	w.place(n, replaceEmpty, at)
}

// place shows n in a new tab at index at, chosen, or in place of an
// untitled tab that holds nothing, alone in the window, when replaceEmpty.
func (w *workspace) place(n *note, replaceEmpty bool, at int) {
	if n.movingBackground && !n.paper && n.ws != nil && w.sticky != n.ws.sticky {
		n.showSettings()
	}
	n.ws = w
	if replaceEmpty && len(w.notes) == 1 {
		if e := w.notes[0]; e.path == "" && !e.edited && !e.closing && e.backgrounds == (backgroundSet{}) {
			w.notes[0] = n
			w.choose(n)
			return
		}
	}
	w.notes = slices.Insert(w.notes, min(max(at, 0), len(w.notes)), n)
	w.choose(n)
}

// choose shows the tab of n.
func (w *workspace) choose(n *note) {
	if i := w.indexOf(n); i >= 0 {
		w.cur, w.reveal = i, true
	}
	w.touch()
	w.redraw()
}

// cycle shows the next tab, or the previous for d -1, going round.
func (w *workspace) cycle(d int) {
	if k := len(w.notes); k > 1 {
		w.cur = ((w.cur+d)%k + k) % k
		w.reveal = true
		w.redraw()
	}
}

// untitledName returns the first name "Untitled N" no tab of any window
// has.
func (w *workspace) untitledName() string {
	for k := 1; ; k++ {
		if name := fmt.Sprintf("Untitled %d", k); !w.group().untitledTaken(name) {
			return name
		}
	}
}

// untitledTaken reports whether an untitled tab of a window has name.
func (g *group) untitledTaken(name string) bool {
	return slices.ContainsFunc(g.windows, func(w *workspace) bool {
		return slices.ContainsFunc(w.notes, func(n *note) bool { return n.path == "" && n.name == name })
	})
}

// newTab opens a tab with a new, untitled document, next to the tab
// shown; in a sticky note, which shows one, a new sticky note.
func (w *workspace) newTab() {
	if w.sticky && len(w.notes) > 0 {
		w.newStickyNote()
		return
	}
	w.addNext(w.untitledNote(), false)
}

// untitledNote returns a new, untitled document, in the mode File > New
// Note Mode chooses: plain text, the Markdown live preview or paper.
func (w *workspace) untitledNote() *note {
	n := newNote("", untitledFile(), textfile.Stamp{})
	n.name = w.untitledName()
	switch w.group().newMode {
	case modeMarkdown:
		n.preview = true
	case modePaper:
		registerPaperFonts()
		n.paper = true
	}
	return n
}

// The modes a new note opens in (File > New Note Mode).
const (
	modePlain    = ""
	modeMarkdown = "markdown"
	modePaper    = "paper"
)

// newModes are the modes of File > New Note Mode, by the ids of their
// menu items, "newmode-" and the mode ("plain" for modePlain).
var newModes = []struct{ id, label string }{
	{modePlain, "Plain Text"}, {modeMarkdown, "Markdown Preview"}, {modePaper, "Paper Mode"},
}

// newModeItem is the id of the menu item of mode.
func newModeItem(mode string) string {
	if mode == modePlain {
		return "newmode-plain"
	}
	return "newmode-" + mode
}

// setNewMode chooses the mode new notes open in, for every window.
func (g *group) setNewMode(mode string) {
	if g.newMode == mode {
		return
	}
	g.newMode = mode
	check(newModeItem(mode), true)
	g.touch()
}

// openNote returns the note of the file at path, if a tab has it.
func (w *workspace) openNote(path string) *note {
	info, err := os.Stat(path)
	for _, n := range w.notes {
		if n.path == "" {
			continue
		}
		if n.path == path {
			return n
		}
		if err == nil {
			if other, err := os.Stat(n.path); err == nil && os.SameFile(info, other) {
				return n
			}
		}
	}
	return nil
}

// readForOpen reads on a worker and returns the main-thread action. If
// Explorer moved something meanwhile, repeat the read with the same action
// (including a sticky note's choice or a search result's selection).
func (w *workspace) readForOpen(g *group, path string, ready func(string, textfile.File, textfile.Stamp, error)) func() {
	w.opening.Add(1)
	before := g.claims.version()
	f, st, err := textfile.Load(path, "")
	return func() {
		w.opening.Add(-1)
		if w.closed {
			return
		}
		retry := func() {
			w.later(func() {
				if w.closed {
					return
				}
				if w.win == nil {
					w.readForOpen(g, path, ready)()
					return
				}
				go func() { w.later(w.readForOpen(g, path, ready)) }()
			})
		}
		if !g.retryRead(path, before, retry) {
			ready(path, f, st, err)
		}
	}
}

// openRead shows the file read from path in a tab, or the tab that has it
// already, in whichever window, or tells why it could not be read. A new tab
// goes to the workspace whose folder holds the file (homeOf), else to w.
func (w *workspace) openRead(path string, f textfile.File, st textfile.Stamp, err error) {
	if o, n := w.group().find(path); n != nil {
		o.choose(n)
		if o != w {
			o.show()
		}
		return
	}
	if err != nil {
		w.showError(fmt.Sprintf("“%s” could not be opened.", filepath.Base(path)), err)
		return
	}
	dst := w.homeOf(path)
	dst.add(newNote(path, f, st), true)
	if dst != w {
		dst.show()
	}
	if w.win != nil || w.group().show != nil {
		go addRecent(path)
	}
}

// open opens files in tabs, reading them on a goroutine; from a sticky
// note, as openInNote does.
func (w *workspace) open(paths []string) {
	if w.sticky {
		w.openInNote(paths)
		return
	}
	if w.win == nil {
		w.openNow(paths)
		return
	}
	g := w.group()
	go func() {
		for _, p := range paths {
			w.later(w.readForOpen(g, p, w.openRead))
		}
	}()
}

// openNow opens files in tabs before the window shows.
func (w *workspace) openNow(paths []string) {
	for _, p := range paths {
		w.readForOpen(w.group(), p, w.openRead)()
	}
}

// openDialog asks which files to open, and opens them.
func (w *workspace) openDialog() {
	go func() {
		paths, err := openPicker(mygo.OpenDialogOptions{Parent: w.win, Filters: openFilters(), Multiple: true})
		if err != nil {
			log.Println("open:", err)
		}
		if len(paths) > 0 {
			w.open(paths)
		}
	}()
}

var (
	textFilter     = mygo.FileFilter{Name: "Text Documents", Extensions: []string{"txt", "log", "ini", "csv"}}
	markdownFilter = mygo.FileFilter{Name: "Markdown Documents", Extensions: []string{"md", "markdown"}}
	allFilter      = mygo.FileFilter{Name: "All Files", Extensions: []string{"*"}}
)

func openFilters() []mygo.FileFilter { return []mygo.FileFilter{allFilter, textFilter, markdownFilter} }
func saveFilters() []mygo.FileFilter { return []mygo.FileFilter{textFilter, markdownFilter, allFilter} }

// addRecent records a file in Open Recent and the system's recent files.
func addRecent(path string) {
	if err := mygo.App.AddRecentDocument(path); err != nil {
		log.Println("recent documents:", err)
	}
}

// saveMode is how save writes a document.
type saveMode int

const (
	saveNormal saveMode = iota // to its file, asking for one when untitled
	saveAs                     // to a file it asks for
	saveAnyway                 // to its file, even when another program changed it
)

// save writes n to its file, as File > Save does, and calls done, when not
// nil, with whether it did.
func (w *workspace) save(n *note, mode saveMode, done func(ok bool)) {
	finish := func(ok bool) {
		if done != nil {
			w.later(func() { done(ok) })
		}
	}
	if n == nil || n.saving {
		finish(false)
		return
	}
	n.saving = true
	saveVer := n.code.Buffer.Version()
	snap, path, st, conflict, name, enc := n.content(), n.path, n.stamp, n.conflict, n.title(), n.saved.Encoding
	g := w.group()
	go func() {
		target := path
		if mode == saveAs || target == "" {
			if target = w.askSavePath(name, path); target == "" {
				w.later(func() { n.saving = false })
				finish(false)
				return
			}
		} else if mode != saveAnyway && (conflict || textfile.ChangedOnDisk(target, st)) {
			// Another program changed the file: merge its changes, and
			// save the result when none clash.
			if f, fst, err := textfile.Load(target, enc); err == nil {
				w.later(func() {
					n.saving = false
					if n.path != path {
						finish(false)
						return
					}
					if !n.takeDisk(f, fst) {
						w.askClash(n, done)
						return
					}
					w.save(n, mode, func(ok bool) {
						if ok {
							n.notice = mergedSavedNotice
							n.touchView()
						}
						if done != nil {
							done(ok)
						}
					})
				})
				return
			}
			switch w.askOverwrite(name) {
			case 0: // Overwrite
			case 1: // Revert
				w.later(func() { n.saving = false; w.revertNow(n) })
				finish(false)
				return
			default:
				w.later(func() { n.saving = false })
				finish(false)
				return
			}
		}
		// Explorer leaves a new place alone until the tab has it.
		c := &claim{to: target, save: true}
		if err := c.clear(g.claims.add(c)); err != nil {
			c.release()
			w.showErrorNow(fmt.Sprintf("“%s” could not be saved.", filepath.Base(target)), err)
			w.later(func() { n.saving = false })
			finish(false)
			return
		}
		written := g.session.guard(n.id, target, snap)
		newSt, err := textfile.Store(target, snap)
		written()
		if err != nil {
			c.release()
		}
		if errors.Is(err, fs.ErrPermission) && mode != saveAs && w.askSaveElsewhere(filepath.Base(target)) {
			w.later(func() { n.saving = false; w.save(n, saveAs, done) })
			return
		}
		if err != nil {
			if !errors.Is(err, fs.ErrPermission) {
				w.showErrorNow(fmt.Sprintf("“%s” could not be saved.", filepath.Base(target)), err)
			}
			w.later(func() { n.saving = false })
			finish(false)
			return
		}
		if w.win != nil {
			addRecent(target)
		}
		w.later(func() {
			n.saving = false
			n.path = target
			c.release()
			n.saved, n.stamp, n.conflict, n.missing = snap, newSt, false, false
			if n.code.Buffer.Version() == saveVer {
				n.code.Buffer.MarkSaved()
				n.savedInBuf = true
			} else {
				n.savedInBuf = false
			}
			n.disk, n.diskStamp, n.baseLost, n.notice = textfile.File{}, textfile.Stamp{}, false, ""
			n.changed() // what was typed while it saved stays edited
			if done != nil {
				done(true)
			}
		})
	}()
}

// saveAll saves every tab with unsaved changes, one after the other.
func (w *workspace) saveAll() {
	var edited []*note
	for _, n := range w.notes {
		if n.edited {
			edited = append(edited, n)
		}
	}
	var next func(i int)
	next = func(i int) {
		if i < len(edited) {
			if edited[i].path == "" {
				w.choose(edited[i]) // show what the dialog names
			}
			w.save(edited[i], saveNormal, func(bool) { next(i + 1) })
		}
	}
	next(0)
}

// revert reads n's file again, dropping its unsaved changes, once the
// user agrees to.
func (w *workspace) revert(n *note) {
	if n == nil || n.path == "" {
		return
	}
	if !n.edited {
		w.revertNow(n)
		return
	}
	name := n.title()
	go func() {
		r, err := messageDialog(mygo.MessageOptions{
			Parent: w.win, Type: mygo.MessageWarning, Buttons: []string{"Revert", "Cancel"}, CancelButton: 1,
			Message: fmt.Sprintf("Revert “%s” to the saved file?", name),
			Detail:  "Your unsaved changes will be lost.",
		})
		if err == nil && r.Button == 0 {
			w.later(func() { w.revertNow(n) })
		}
	}()
}

// revertNow reads n's file again, with the encoding it was read with.
func (w *workspace) revertNow(n *note) {
	path, id := n.path, n.saved.Encoding
	if path == "" {
		return
	}
	go func() {
		f, st, err := textfile.Load(path, id)
		w.later(func() {
			if n.path != path {
				return
			}
			if err != nil {
				w.showError(fmt.Sprintf("“%s” could not be read.", filepath.Base(path)), err)
				return
			}
			n.load(f, st)
			n.changed()
		})
	}()
}

// closeTab closes the tab of n, asking first whether to save its unsaved
// changes, and calls done, when not nil, with whether it closed.
func (w *workspace) closeTab(n *note, done func(closed bool)) {
	if done == nil {
		done = func(bool) {}
	}
	if n == nil || n.closing || w.indexOf(n) < 0 {
		done(false)
		return
	}
	if !n.edited {
		w.remove(n)
		done(true)
		return
	}
	n.closing = true
	if !w.fronts() {
		w.group().focus(w) // show what the question names
	}
	w.choose(n)
	name, untitled := n.title(), n.path == ""
	go func() {
		answer := askToSave(w, name, untitled)
		w.later(func() {
			n.closing = false
			switch answer {
			case answerSave:
				w.save(n, saveNormal, func(ok bool) {
					if ok {
						w.remove(n)
					}
					done(ok)
				})
			case answerDiscard:
				w.remove(n)
				done(true)
			default:
				done(false)
			}
		})
	}()
}

// closeTabs closes tabs one after the other, until one is canceled.
func (w *workspace) closeTabs(list []*note) {
	if len(list) > 0 {
		w.closeTab(list[0], func(closed bool) {
			if closed {
				w.closeTabs(list[1:])
			}
		})
	}
}

// remove takes the tab of n away. The window always has a tab: the last
// one closed gives its place to an untitled document.
func (w *workspace) remove(n *note) {
	i := w.indexOf(n)
	if i < 0 {
		return
	}
	w.rememberClosed(n, i)
	w.notes = slices.Delete(w.notes, i, i+1)
	if i < w.cur || w.cur >= len(w.notes) {
		w.cur = max(0, w.cur-1)
	}
	if len(w.notes) == 0 {
		w.newTab()
	}
	w.reveal = true
	w.touch()
	w.redraw()
}

// checkDisk looks at the files of the tabs, as the window comes to the
// front and every watchInterval: one another program changed is read
// again, or merged with the tab's unsaved changes (applyDisk).
func (w *workspace) checkDisk() {
	if w.checking {
		return
	}
	probes := w.diskProbes()
	if len(probes) == 0 {
		return
	}
	w.checking = true
	go func() {
		probes := probeDisk(probes)
		w.later(func() {
			w.checking = false
			w.applyDisk(probes)
		})
	}()
}

// answer is what a question about unsaved changes got.
type answer int

const (
	answerCancel answer = iota
	answerSave
	answerDiscard
)

// askToSave asks whether to save a document's changes before its tab
// closes, with the buttons where each platform puts them.
// It runs on a goroutine; tests replace it.
var askToSave = func(w *workspace, name string, untitled bool) answer {
	save := "Save"
	if untitled {
		save = "Save…"
	}
	buttons, saveAt, discardAt := []string{save, "Don't Save", "Cancel"}, 0, 1
	cancelAt := 2
	if runtime.GOOS == "darwin" {
		buttons, discardAt, cancelAt = []string{save, "Cancel", "Don't Save"}, 2, 1
	}
	r, err := messageDialog(mygo.MessageOptions{
		Parent: w.win, Type: mygo.MessageWarning, Buttons: buttons, CancelButton: cancelAt,
		Message: fmt.Sprintf("Do you want to save the changes to “%s”?", name),
		Detail:  "Your changes will be lost if you don't save them.",
	})
	switch {
	case err != nil:
		return answerCancel
	case r.Button == saveAt:
		return answerSave
	case r.Button == discardAt:
		return answerDiscard
	}
	return answerCancel
}

// askSavePath asks where to save a document; "" is canceled.
func (w *workspace) askSavePath(name, path string) string {
	def := path
	if def == "" {
		def = name + ".txt"
	}
	p, err := savePicker(mygo.SaveDialogOptions{Parent: w.win, DefaultPath: def, Filters: saveFilters()})
	if err != nil {
		log.Println("save:", err)
		return ""
	}
	return p
}

// askOverwrite asks what to do with a file another program changed:
// 0 overwrites it, 1 reverts to it, and anything else cancels.
func (w *workspace) askOverwrite(name string) int {
	r, err := messageDialog(mygo.MessageOptions{
		Parent: w.win, Type: mygo.MessageWarning, Buttons: []string{"Overwrite", "Revert", "Cancel"}, CancelButton: 2,
		Message: fmt.Sprintf("Another program changed “%s”.", name),
		Detail:  "Overwrite it with your version, or revert to the file's?",
	})
	if err != nil {
		return -1
	}
	return r.Button
}

// askSaveElsewhere asks whether to save a file that can't be written to
// another file.
func (w *workspace) askSaveElsewhere(name string) bool {
	r, err := messageDialog(mygo.MessageOptions{
		Parent: w.win, Type: mygo.MessageWarning, Buttons: []string{"Save As…", "Cancel"}, CancelButton: 1,
		Message: fmt.Sprintf("“%s” can't be written.", name),
		Detail:  "It is read-only, or you don't have permission to change it. Save it as another file?",
	})
	return err == nil && r.Button == 0
}

// showError tells why something failed, without waiting.
func (w *workspace) showError(message string, err error) {
	if w == nil {
		return
	}
	go w.showErrorNow(message, err)
}

// showErrorNow tells why something failed, on a goroutine.
func (w *workspace) showErrorNow(message string, err error) {
	log.Println(message, err)
	if w.win == nil {
		return
	}
	messageDialog(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageError, Message: message, Detail: err.Error()})
}

// ---- The window ----

// view makes the window of w: the bar of its workspaces, when it holds
// several, and the one it shows.
func (w *workspace) view() {
	g, f := w.group(), w.frame
	// A window that loses its last workspace closes: until then it goes on
	// showing it.
	last := g.front(f)
	front := func() *workspace {
		f.moves.Get()
		if o := g.front(f); o != nil {
			last = o
		}
		return last
	}
	// Files dropped anywhere on the window, from Explorer, Finder or a file
	// manager, open in tabs, and a folder in Explorer.
	fileOver := ui.NewSignal(false)
	followLook(front)
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Ref(&f.root).
		OnFileDrop(func(paths []string) {
			if o := g.front(f); o != nil {
				o.openDropped(paths)
			}
		}).OnFileDragOver(fileOver.Set).
		Children(func() {
			ui.Show(func() bool { f.moves.Get(); return len(g.spaces(f)) > 1 }, func() { g.rail(f) })
			ui.DynamicOn(front, func(o *workspace) {
				if o != nil {
					o.content()
				}
			})
			ui.Show(fileOver, dropHint)
		})
	ui.Watch(func() int { f.moves.Get(); return len(g.spaces(f)) }, func(int, int) {
		if o := g.target(); o != nil && o.frame == f {
			o.checkSpaceMenus()
		}
	})
}

// content makes what the window shows of w: the tabs, and the document of
// the one shown.
func (w *workspace) content() {
	ui.Column().Key("workspace-content").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).
		OnScroll(w.wheelZoom).OnPinch(w.pinchZoom).
		Children(func() {
			w.palettes()
			w.searchDialog()
			w.registerKeys()
			ui.DynamicOn(func() bool { w.ver.Get(); return w.sticky }, func(sticky bool) {
				if sticky {
					w.stickyBar()
				} else {
					w.tabBar()
				}
			})
			w.explorerSplit(func() {
				ui.DynamicOn(func() *note { w.ver.Get(); return w.active() }, func(n *note) {
					if n != nil {
						ui.Column().Key("doc-"+n.id).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(n.view)
					}
				})
			})
		})
	// The menus follow the tab shown, and the window's title its name.
	ui.Watch(func() *note { w.ver.Get(); return w.active() }, func(n, _ *note) {
		w.shown = n
		if w.group().target() == w {
			syncMenus(n)
		}
		w.touch()
	})
	ui.Watch(func() windowTitle {
		w.ver.Get()
		n := w.active()
		if n == nil {
			return windowTitle{}
		}
		n.ver.Get()
		return windowTitle{n.title(), n.path, n.edited}
	}, func(t, _ windowTitle) { w.syncWindow(t) })
}

// dropHint covers the window while files are dragged over it, to tell
// that dropping them opens them.
func dropHint() {
	t := ui.Untrack(ui.Current().Theme)
	ui.Column().Key("drop-hint").Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderWidth(2), s.BorderColor(s.Palette.Accent)).Children(func() {
		ui.Text("Drop to open").Style(s.FontSize(t.FontSize+2), s.TextColor(s.Palette.AccentText), s.Background(s.Palette.Accent),
			s.Padding(t.Space(1.5), t.Space(3)), s.Radius(t.Radius))
	})
}

// tabIDs names the tabs of w, in order: the list of tabs is made anew
// when it changes.
func (w *workspace) tabIDs() string {
	ids := make([]string, len(w.notes))
	for i, n := range w.notes {
		ids[i] = n.id
	}
	return strings.Join(ids, ",")
}

// tabBar makes the row of tabs and the button that adds one.
func (w *workspace) tabBar() {
	t := ui.Untrack(ui.Current().Theme)
	// A tab dropped past the others goes last.
	ui.Row().Key("tab-bar").Style(s.Width(s.Fill), s.Align(s.Center), s.Background(s.Palette.Surface)).
		OnDrop(func(n *note, _ ui.Point) { w.moveTab(n, len(w.notes)-1) }).
		Children(func() {
			ui.ScrollView().Key("tab-scroll").Scrollbars(false).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1)).Children(func() {
				ui.DynamicOn(func() string { w.ver.Get(); return w.tabIDs() }, func(string) { w.tabList() })
			})
			ui.ButtonBase().Key("new-tab").Label("New tab").Tooltip(w.keyTip("New tab", "file.new")).
				Style(s.Width(t.Space(7)), s.Height(t.Space(7)), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius), s.Margin(0, t.Space(1)),
					s.Hover(s.Background(s.Palette.SurfaceHover))).
				Children(func() {
					ui.Text("+").Style(s.FontSize(t.FontSize+3), s.TextColor(s.Palette.TextMuted))
				}).
				OnClick(w.newTab)
		})
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border))
}

// tabList makes the tabs, one per document, of which the one shown
// follows w.cur.
func (w *workspace) tabList() {
	t := ui.Untrack(ui.Current().Theme)
	sel := ui.NewSignal(w.cur)
	tabs := ui.TabsBase(sel)
	els := make([]ui.Element, len(w.notes))
	tabs.List.Style(s.Gap(t.Space(0.5)), s.Padding(t.Space(1), t.Space(1), 0)).Label("Open documents").Children(func() {
		for i, n := range w.notes {
			els[i] = w.tab(tabs, sel, i, n)
		}
	})
	// A tab clicked, or chosen with the arrows, shows; the tab shown is
	// chosen, and scrolled into view when it was just chosen.
	ui.Watch(sel.Get, func(i, _ int) {
		if i != w.cur && i >= 0 && i < len(w.notes) {
			w.choose(w.notes[i])
		}
	})
	ui.Watch(func() int { w.ver.Get(); return w.cur }, func(i, _ int) {
		sel.Set(i)
		if w.reveal && i >= 0 && i < len(els) {
			w.reveal = false
			els[i].ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

// tab makes the tab of n, the i-th: its name, and a button that closes
// it, which shows a dot while it has unsaved changes. A middle click
// closes it too, and its menu has the commands of Notepad++'s.
func (w *workspace) tab(tabs *ui.TabsParts, sel *ui.Signal[int], i int, n *note) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	hovered := ui.NewSignal(false)
	over := ui.NewSignal(false) // another tab is dragged over it
	on := func() bool { return sel.Get() == i }
	title := func() string { n.ver.Get(); return n.title() }
	tab := tabs.Tab().Key(n.id).Label(title).
		Tooltip(func() string {
			n.ver.Get()
			if n.path == "" {
				return n.name + " (not saved)"
			}
			return n.path
		}).
		Style(s.Direction(s.Horizontal), s.Padding(t.Space(1.5), t.Space(1), t.Space(1.5), t.Space(3)), s.Gap(t.Space(1)),
			s.Align(s.Center), s.Radius(t.Radius, t.Radius, 0, 0),
			s.Background(func() s.Color {
				switch {
				case over.Get():
					return s.Palette.Accent.Alpha(0.18)
				case on():
					return s.Palette.Background
				case hovered.Get():
					return s.Palette.SurfaceHover
				}
				return s.Transparent
			}),
			s.TextColor(func() s.Color {
				if over.Get() || on() || hovered.Get() {
					return s.Palette.Text
				}
				return s.Palette.TextMuted
			})).
		OnHover(hovered.Set).
		// Dragged, it goes where it is dropped: onto another tab, which it
		// takes the place of, or out of the window.
		Drag(n).
		OnDragOver(func(v *note, in bool) { over.Set(in && v != n) }).
		OnDrop(func(v *note, _ ui.Point) {
			over.Set(false)
			if v != n {
				w.moveTab(v, w.indexOf(n))
			}
		}).
		OnDragMissed(func(at ui.Point) { w.dragMissed(n, at) }).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 2 {
				w.closeTab(n, nil)
			}
		}).
		ContextMenu(func(m *ui.Menu) {
			for _, act := range w.tabActions(n, c) {
				if act.name == "" {
					m.Separator()
					continue
				}
				m.Item(act.name).Disabled(act.disabled).OnClick(act.run)
			}
		})
	tab.Children(func() {
		ui.Text(title).Style(s.SingleLine(true), s.MaxWidth(t.Space(50)))
		ui.ButtonBase().Key("close").Label(func() string { return "Close " + title() }).Tooltip(w.keyTip("Close", "file.close")).KeepFocus().
			Style(s.Width(t.Space(5)), s.Height(t.Space(5)), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius-2),
				s.Hover(s.Background(s.Palette.Border))).
			Children(func() {
				ui.Text(func() string {
					n.ver.Get()
					if n.edited && !hovered.Get() {
						return "●"
					}
					return "×"
				}).Style(s.FontSize(t.FontSize - 1))
			}).
			OnClick(func() { w.closeTab(n, nil) })
	})
	return tab
}

type tabAction struct {
	name     string
	disabled bool
	run      func()
}

func (w *workspace) tabActions(n *note, c *ui.Context) []tabAction {
	at := w.indexOf(n)
	return []tabAction{
		{"Close", false, func() { w.closeTab(n, nil) }},
		{"Close Others", len(w.notes) < 2, func() {
			w.closeTabs(slices.DeleteFunc(slices.Clone(w.notes), func(o *note) bool { return o == n }))
		}},
		{"Close Tabs to the Right", at+1 >= len(w.notes), func() {
			if i := w.indexOf(n); i >= 0 {
				w.closeTabs(slices.Clone(w.notes[i+1:]))
			}
		}},
		{"Close All", false, func() { w.closeTabs(slices.Clone(w.notes)) }},
		{reopenClosedLabel, len(w.group().closedTabs) == 0, w.reopenClosed},
		{},
		{"Move to New Window", len(w.notes) < 2, func() { w.moveToNewWindow(n) }},
		{"Open as Sticky Note", false, func() { w.stickyNote(n) }},
		{},
		{"Copy Full Path", n.path == "", func() { c.WriteClipboard(n.path) }},
		{"Copy File Name", false, func() { c.WriteClipboard(n.title()) }},
		{"Show in Folder", n.path == "", func() { mygo.Shell.ShowItemInFolder(n.path) }},
	}
}

// windowTitle is what the window's title shows of the tab shown.
type windowTitle struct {
	name, path string
	edited     bool
}

// syncWindow gives the window the name of the tab shown, marked while it
// has unsaved changes, as Notepad and Notepad++ do.
func (w *workspace) syncWindow(n windowTitle) {
	if w.win == nil || n.name == "" {
		return
	}
	title := n.name
	if runtime.GOOS != "darwin" {
		title += " - " + titleName()
	}
	if title != w.title {
		w.title = title
		w.win.SetTitle(title)
	}
	if n.edited != w.edited {
		w.edited = n.edited
		w.win.SetDocumentEdited(n.edited)
	}
	if n.path != w.file {
		w.file = n.path
		w.win.SetRepresentedFile(n.path)
	}
}

// fileArgs returns the files among command line arguments, as absolute
// paths; relative ones are in wd.
func fileArgs(args []string, wd string) []string {
	var paths []string
	for _, a := range args {
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		p := filepath.Clean(a)
		if !filepath.IsAbs(p) {
			p = filepath.Join(wd, p)
		}
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			paths = append(paths, p)
		}
	}
	return paths
}
