package main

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

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// workspace is a window and its tabs, one per open document, as
// Notepad++ shows them; the app's windows are a group (windows.go). Its fields and methods belong to the main thread;
// dialogs and file I/O run on goroutines, which hand their results back
// with later.
type workspace struct {
	win   *mygo.Window // nil in tests
	notes []*note
	cur   int // the index of the tab shown

	shown  *note // the tab the window last showed
	reveal bool  // scroll the tab shown into view

	// What the window shows of the tab shown.
	title  string
	edited bool
	file   string

	g      *group          // the app's windows; see group()
	closed bool            // its window closes, its tabs gone
	bounds *mygo.Rectangle // where the session had its window
	size   ui.Rect         // the window's content, as last built
}

// active returns the note of the tab shown.
func (w *workspace) active() *note {
	if w == nil || len(w.notes) == 0 {
		return nil
	}
	return w.notes[max(0, min(w.cur, len(w.notes)-1))]
}

func (w *workspace) indexOf(n *note) int { return slices.Index(w.notes, n) }

// redraw builds the window again.
func (w *workspace) redraw() {
	if w != nil && w.win != nil {
		w.win.Update(func() {})
	}
}

// later runs fn on the main thread, from a goroutine, and redraws.
func (w *workspace) later(fn func()) {
	if w.win != nil {
		w.win.Update(fn)
	} else {
		fn()
	}
}

// add shows n in a new tab, chosen. An untitled tab that holds nothing,
// alone in the window, gives its place to a file opened, as in Notepad++.
func (w *workspace) add(n *note, replaceEmpty bool) {
	n.ws = w
	if replaceEmpty && len(w.notes) == 1 {
		if e := w.notes[0]; e.path == "" && !e.edited && !e.closing {
			w.notes[0] = n
			w.choose(n)
			return
		}
	}
	w.notes = append(w.notes, n)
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

// newTab opens a tab with a new, untitled document.
func (w *workspace) newTab() {
	n := newNote("", untitledFile(), stamp{})
	n.name = w.untitledName()
	w.add(n, false)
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

// openRead shows the file read from path in a tab, or the tab that has it
// already, in whichever window, or tells why it could not be read.
func (w *workspace) openRead(path string, f file, st stamp, err error) {
	if o, n := w.group().find(path); n != nil {
		o.choose(n)
		if o != w && o.win != nil {
			o.win.Show()
			o.win.Focus()
		}
		return
	}
	if err != nil {
		w.showError(fmt.Sprintf("“%s” could not be opened.", filepath.Base(path)), err)
		return
	}
	w.add(newNote(path, f, st), true)
	go addRecent(path)
}

// open opens files in tabs, reading them on a goroutine.
func (w *workspace) open(paths []string) {
	if w.win == nil {
		w.openNow(paths)
		return
	}
	go func() {
		for _, p := range paths {
			f, st, err := loadFile(p, "")
			w.later(func() { w.openRead(p, f, st, err) })
		}
	}()
}

// openDropped opens the files dropped on the window; folders it leaves.
func (w *workspace) openDropped(paths []string) {
	if files := fileArgs(paths, ""); len(files) > 0 {
		w.open(files)
	}
}

// openNow opens files in tabs before the window shows.
func (w *workspace) openNow(paths []string) {
	for _, p := range paths {
		f, st, err := loadFile(p, "")
		w.openRead(p, f, st, err)
	}
}

// openDialog asks which files to open, and opens them.
func (w *workspace) openDialog() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.win, Filters: openFilters(), Multiple: true})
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
	snap, path, st, conflict, name := n.content(), n.path, n.stamp, n.conflict, n.title()
	go func() {
		target := path
		if mode == saveAs || target == "" {
			if target = w.askSavePath(name, path); target == "" {
				w.later(func() { n.saving = false })
				finish(false)
				return
			}
		} else if mode != saveAnyway && (conflict || changedOnDisk(target, st)) {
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
		newSt, err := storeFile(target, snap)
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
		addRecent(target)
		w.later(func() {
			n.saving = false
			n.path = target
			n.saved, n.stamp, n.conflict, n.missing = snap, newSt, false, false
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
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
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
		f, st, err := loadFile(path, id)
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
	w.choose(n)
	name, untitled := n.title(), n.path == ""
	go func() {
		answer := w.askToSave(name, untitled)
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
// front: one another program changed is read again, unless it has unsaved
// changes, which puts it in conflict.
func (w *workspace) checkDisk() {
	type probe struct {
		n      *note
		path   string
		st     stamp
		edited bool
		enc    string
	}
	var probes []probe
	for _, n := range w.notes {
		if n.path != "" && !n.saving {
			probes = append(probes, probe{n, n.path, n.stamp, n.edited, n.saved.Encoding})
		}
	}
	go func() {
		for _, p := range probes {
			info, err := os.Stat(p.path)
			gone := errors.Is(err, fs.ErrNotExist)
			changed := err == nil && stampOf(info) != p.st
			var f file
			var st stamp
			var rerr error
			if changed && !p.edited {
				f, st, rerr = loadFile(p.path, p.enc)
			}
			w.later(func() {
				n := p.n
				if n.path != p.path || n.stamp != p.st || n.saving {
					return // it changed meanwhile
				}
				n.missing = gone
				switch {
				case !changed:
				case n.edited:
					n.conflict = true
				case !p.edited && rerr == nil:
					n.load(f, st)
					n.changed()
				}
			})
		}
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
func (w *workspace) askToSave(name string, untitled bool) answer {
	save := "Save"
	if untitled {
		save = "Save…"
	}
	buttons, saveAt, discardAt := []string{save, "Don't Save", "Cancel"}, 0, 1
	cancelAt := 2
	if runtime.GOOS == "darwin" {
		buttons, discardAt, cancelAt = []string{save, "Cancel", "Don't Save"}, 2, 1
	}
	r, err := mygo.Dialog.Message(mygo.MessageOptions{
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
	p, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w.win, DefaultPath: def, Filters: saveFilters()})
	if err != nil {
		log.Println("save:", err)
		return ""
	}
	return p
}

// askOverwrite asks what to do with a file another program changed:
// 0 overwrites it, 1 reverts to it, and anything else cancels.
func (w *workspace) askOverwrite(name string) int {
	r, err := mygo.Dialog.Message(mygo.MessageOptions{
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
	r, err := mygo.Dialog.Message(mygo.MessageOptions{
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
	mygo.Dialog.Message(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageError, Message: message, Detail: err.Error()})
}

// ---- The window ----

// view builds the window: the tabs, and the document of the one shown.
func (w *workspace) view(c *ui.Context) {
	// What the tabs ask is done once they are built, not while the list
	// they are in is.
	var actions []func()
	act := func(fn func()) { actions = append(actions, fn) }
	n := w.active()
	if n != w.shown {
		w.shown = n
		syncMenus(n)
		w.touch()
	}
	// Files dropped anywhere on the window, from Explorer, Finder or a file
	// manager, open in tabs.
	root := ui.Column(c).Fill().HandleInput(w.zoomInput)
	w.size = root.Bounds()
	if files := root.DroppedFiles(); files != nil {
		act(func() { w.openDropped(files) })
	}
	over := root.FileDragOver()
	root.Children(func() {
		c.OnShortcut(ui.Ctrl, ui.KeyTab, func() { w.cycle(1) })
		c.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { w.cycle(-1) })
		w.tabBar(c, act)
		if n != nil {
			ui.Column(c.Key("doc-" + n.id)).Grow(1).FillWidth().Children(func() { n.view(c) })
		}
		if over {
			dropHint(c)
		}
	})
	w.syncWindow(n)
	for _, fn := range actions {
		fn()
	}
	if len(actions) > 0 {
		c.Invalidate()
	}
}

// dropHint covers the window while files are dragged over it, to tell
// that dropping them opens them.
func dropHint(c *ui.Context) {
	t := c.Theme()
	ui.Column(c.Key("drop-hint")).Absolute().Top(0).Right(0).Bottom(0).Left(0).Center().
		Background(t.Accent.Alpha(0.08)).Border(2, t.Accent).Children(func() {
		ui.Text(c, "Drop to open").FontSize(t.FontSize+2).TextColor(t.AccentText).
			Background(t.Accent).Padding(t.Space(1.5), t.Space(3)).Radius(t.Radius)
	})
}

// tabBar builds the row of tabs and the button that adds one.
func (w *workspace) tabBar(c *ui.Context, act func(func())) {
	t := c.Theme()
	bar := ui.Row(c.Key("tab-bar")).FillWidth().AlignItems(ui.Center).Background(t.Surface)
	// A tab dropped past the others goes last.
	if n, ok := ui.Drop[*note](bar); ok {
		act(func() { w.moveTab(n, len(w.notes)-1) })
	}
	bar.Children(func() {
		ui.ScrollHorizontal(c.Key("tab-scroll")).Grow(1).Scrollbars(false).Children(func() {
			tabs := ui.TabsBase(c, &w.cur, len(w.notes))
			tabs.List.Gap(t.Space(0.5)).Padding(t.Space(1), t.Space(1), 0).Label("Open documents").Children(func() {
				for i, n := range w.notes {
					w.tab(c, tabs, i, n, act)
				}
			})
		})
		if ui.ButtonBase(c.Key("new-tab")).Size(t.Space(7), t.Space(7)).Center().Radius(t.Radius).
			Margin(0, t.Space(1)).Label("New tab").Tooltip("New tab (Ctrl+N)").Children(func() {
			ui.Text(c, "+").FontSize(t.FontSize + 3).TextColor(t.TextMuted)
		}).Clicked() {
			act(w.newTab)
		}
	})
	ui.Box(c).Height(1).FillWidth().Background(t.Border)
}

// tab builds the tab of n: its name, and a button that closes it, which
// shows a dot while it has unsaved changes. A middle click closes it too,
// and its menu has the commands of Notepad++'s.
func (w *workspace) tab(c *ui.Context, tabs ui.TabsParts, i int, n *note, act func(func())) {
	t := c.Theme()
	on := i == w.cur
	tip := n.path
	if tip == "" {
		tip = n.name + " (not saved)"
	}
	c.Key(n.id)
	tab := tabs.Tab(i).Padding(t.Space(1.5), t.Space(1), t.Space(1.5), t.Space(3)).Gap(t.Space(1)).
		AlignItems(ui.Center).Radius(t.Radius, t.Radius, 0, 0).Label(n.title()).Tooltip(tip)
	hovered := tab.Hovered()
	// Dragged, it goes where it is dropped: onto another tab, which it
	// takes the place of, or out of the window.
	tab.Drag(n)
	over, isOver := ui.DragOver[*note](tab)
	if v, ok := ui.Drop[*note](tab); ok && v != n {
		act(func() { w.moveTab(v, w.indexOf(n)) })
	}
	if at, ok := tab.DragMissed(); ok {
		act(func() { w.dragMissed(n, at) })
	}
	switch {
	case isOver && over != n:
		tab.Background(t.Accent.Alpha(0.18)).TextColor(t.Text)
	case on:
		tab.Background(t.Background).TextColor(t.Text)
	case hovered:
		tab.Background(t.SurfaceHover).TextColor(t.Text)
	default:
		tab.TextColor(t.TextMuted)
	}
	if on && w.reveal {
		w.reveal = false
		tab.ScrollIntoView()
	}
	if b, ok := tab.PressedButton(); ok && b == 2 {
		act(func() { w.closeTab(n, nil) })
	}
	tab.ContextMenu(func(m *ui.Menu) {
		others := slices.DeleteFunc(slices.Clone(w.notes), func(o *note) bool { return o == n })
		right := slices.Clone(w.notes[min(i+1, len(w.notes)):])
		if m.Item("Close").Chosen() {
			act(func() { w.closeTab(n, nil) })
		}
		if m.Item("Close Others").Disabled(len(others) == 0).Chosen() {
			act(func() { w.closeTabs(others) })
		}
		if m.Item("Close Tabs to the Right").Disabled(len(right) == 0).Chosen() {
			act(func() { w.closeTabs(right) })
		}
		if m.Item("Close All").Chosen() {
			act(func() { w.closeTabs(slices.Clone(w.notes)) })
		}
		m.Separator()
		if m.Item("Move to New Window").Disabled(len(w.notes) < 2).Chosen() {
			act(func() { w.moveToNewWindow(n) })
		}
		m.Separator()
		if m.Item("Copy Full Path").Disabled(n.path == "").Chosen() {
			c.Services().WriteClipboard(n.path)
		}
		if m.Item("Copy File Name").Chosen() {
			c.Services().WriteClipboard(n.title())
		}
		if m.Item("Show in Folder").Disabled(n.path == "").Chosen() {
			mygo.Shell.ShowItemInFolder(n.path)
		}
	})
	tab.Children(func() {
		ui.Text(c, n.title()).SingleLine().MaxWidth(t.Space(50))
		closeButton := ui.ButtonBase(c.Key("close")).Size(t.Space(5), t.Space(5)).Center().Radius(t.Radius - 2).
			Label("Close " + n.title()).Tooltip("Close (Ctrl+W)").KeepFocus()
		if closeButton.Hovered() {
			closeButton.Background(t.Border)
		}
		mark := "×"
		if n.edited && !hovered {
			mark = "●"
		}
		closeButton.Children(func() { ui.Text(c, mark).FontSize(t.FontSize - 1) })
		if closeButton.Clicked() {
			act(func() { w.closeTab(n, nil) })
		}
	})
}

// syncWindow gives the window the name of the tab shown, marked while it
// has unsaved changes, as Notepad and Notepad++ do.
func (w *workspace) syncWindow(n *note) {
	if w.win == nil || n == nil {
		return
	}
	title := n.title()
	if runtime.GOOS != "darwin" {
		title += " - " + appName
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
