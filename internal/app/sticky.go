package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

// A window can be a sticky note: no title bar, no menu bar (Alt or F10
// shows it, and its shortcuts work all along), no tabs and no status bar,
// only the text under a slim bar that moves the window. Each note has a
// color of its own (colors.go), which the drop of its bar, or a right
// click on it, chooses. The bar has a red pin that keeps the note above
// other windows, a button that makes it a window again, and one that
// closes it. Ctrl+N makes another note. A file opened from a note takes
// the place of an empty new document; otherwise the note asks whether it
// opens in a new sticky note or replaces what the note shows. A note
// holding several documents, as one whose replacing was canceled, shows
// which of them it shows, as "1/2", a menu of them. The session keeps
// notes as they were, pinned or not.

// stickyWidth and stickyHeight are the size of a new sticky note.
const stickyWidth, stickyHeight = 340, 340

// pinRed is the color of the pin of a note kept on top.
var pinRed = s.Hex("#e5484d")

// stickyIcons are the icons of the bar of a sticky note, parsed the first
// time one shows.
var stickyIcons = sync.OnceValue(func() (ic struct{ pin, pinned, window, close, plus, color *ui.SVG }) {
	svg := func(body string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">` + body + `</svg>`))
	}
	const head = `M5.5 1.75h5a.75.75 0 0 1 0 1.5h-.4l.55 3.6c1.35.6 2.1 1.55 2.1 2.65H3.25c0-1.1.75-2.05 2.1-2.65l.55-3.6h-.4a.75.75 0 0 1 0-1.5Z`
	const needle = `<path d="M8 9.5v5" stroke="#000" stroke-width="1.5" stroke-linecap="round"/>`
	ic.pin = svg(`<path d="` + head + `" fill="none" stroke="#000" stroke-width="1.2" stroke-linejoin="round"/>` + needle)
	ic.pinned = svg(`<path d="` + head + `" fill="#000"/>` + needle)
	ic.window = svg(`<rect x="2.5" y="3" width="11" height="10" rx="1.5" fill="none" stroke="#000" stroke-width="1.3"/><path d="M2.5 6h11" stroke="#000" stroke-width="1.3"/>`)
	ic.close = svg(`<path d="M4.5 4.5l7 7M11.5 4.5l-7 7" stroke="#000" stroke-width="1.5" stroke-linecap="round"/>`)
	ic.color = svg(`<path d="M8 2.2c2.5 3 4.2 5.1 4.2 7.1a4.2 4.2 0 0 1-8.4 0c0-2 1.7-4.1 4.2-7.1Z" fill="none" stroke="#000" stroke-width="1.3" stroke-linejoin="round"/><path d="M5.4 9.6a2.6 2.6 0 0 0 2.6 2.4" fill="none" stroke="#000" stroke-width="1.2" stroke-linecap="round"/>`)
	ic.plus = svg(`<path d="M8 3.5v9M3.5 8h9" stroke="#000" stroke-width="1.5" stroke-linecap="round"/>`)
	return ic
})

// setSticky makes the window of w a sticky note, or a window with tabs
// again. A window's title bar is made with it, so a new window takes the
// place of the old, where it was: as large as a note, or as the window
// was before it became one. A workspace that shares its window leaves it to
// become a note, and goes back to it, while it is open, to be one again.
func (w *workspace) setSticky(v bool) {
	if w.sticky == v {
		return
	}
	w.sticky = v
	for _, n := range w.notes {
		if !n.paper && n.movingBackground {
			n.showSettings()
		}
	}
	w.zoomScroll = 0
	// A sticky note has no Explorer: its folder waits for the window to come
	// back.
	x := w.explorer()
	x.stop()
	x.naming.close()
	x.changed()
	g := w.group()
	old, alone := w.win, !w.shared()
	home := w.home
	w.home = nil
	if v && !alone {
		w.home = w.frame
		w.leave()
		g.focus(w)
	}
	if !v && homeOf(g, home) != nil {
		w.enter(home)
		w.show()
	} else if old != nil && g.show != nil {
		b := old.Bounds()
		width, height := stickyWidth, stickyHeight
		if v {
			w.normal = &b
		} else if w.normal != nil {
			width, height = w.normal.Width, w.normal.Height
		} else {
			width, height = deskWidth, deskHeight
		}
		w.places = nil // those of a window of the other kind, and size
		g.show(w, &mygo.Point{X: b.X, Y: b.Y}, width, height)
		if alone {
			old.Close() // the window shown now is w.win: closing the old one closes nothing of w's
		}
		w.win.Focus()
	}
	x.sync()
	syncMenus(w.active())
	g.touch()
	w.redraw()
}

// homeOf is the workspace the window home shows, nil when it is no more one
// with tabs that a note can go back to.
func homeOf(g *group, home *frame) *workspace {
	if home == nil {
		return nil
	}
	if o := g.front(home); o != nil && !o.sticky {
		return o
	}
	return nil
}

// setPinned keeps the window of w above other windows, or not.
func (w *workspace) setPinned(v bool) {
	if w.pinned == v {
		return
	}
	w.pinned = v
	if w.win != nil {
		w.win.SetAlwaysOnTop(v)
	}
	check("on-top", v)
	w.touch()
	w.redraw()
}

// stickyNote shows the tab of n as a sticky note: in a note of its own,
// beside the window, or the window itself when it is its only tab.
func (w *workspace) stickyNote(n *note) {
	if len(w.notes) == 1 && w.notes[0] == n {
		w.setSticky(true)
		return
	}
	w.newWindowWith(n, w.cascade(), true)
}

// newStickyNote opens an untitled document in a new sticky note, beside
// the window of w.
func (w *workspace) newStickyNote() {
	w.noteWith(w.untitledNote())
}

// toggleSticky is View > Sticky Note: from a window with tabs, the tab
// shown alone becomes a sticky note (stickyNote); a sticky note goes back
// to the tabs (unstick).
func (w *workspace) toggleSticky() {
	if w.sticky {
		w.unstick()
		return
	}
	if n := w.active(); n != nil {
		w.stickyNote(n)
	}
}

// unstick shows the documents of the sticky note of w as tabs again: in
// the window with tabs last focused, right after its tab shown, as the
// note closes. With no other window with tabs, the note becomes one, as does
// a note that was a window with a folder open, which it has again.
func (w *workspace) unstick() {
	g := w.group()
	d := g.desk()
	if !w.sticky {
		return
	}
	if d == nil || d == w || w.folder != nil && w.folder.root != "" {
		w.setSticky(false)
		return
	}
	shown := w.active()
	for _, n := range slices.Clone(w.notes) {
		w.detach(n) // the last one gone, the note closes
		d.addNext(n, true)
	}
	if shown != nil {
		d.choose(shown)
	}
	d.show()
	syncMenus(d.active())
}

// noteWith shows n, a document of no window yet, in a new sticky note
// beside the window of w, in the color of w's note, and returns its
// workspace.
func (w *workspace) noteWith(n *note) *workspace {
	g := w.group()
	nw := g.newWorkspace()
	nw.sticky = true
	nw.color = w.noteColorOf()
	nw.add(n, false)
	g.focus(nw)
	if g.show != nil {
		g.show(nw, w.cascade(), stickyWidth, stickyHeight)
	}
	g.touch()
	return nw
}

// openChoice is how files opened from a sticky note open.
type openChoice int

const (
	openCancel  openChoice = iota
	openNewNote            // each in a new sticky note
	openReplace            // the first in place of the document the note shows
)

// askOpenInNote asks how the files names open from the note of w, which
// shows the document current. It runs on a goroutine; tests replace it.
var askOpenInNote = func(w *workspace, names []string, current string) openChoice {
	message := fmt.Sprintf("Open “%s” in a new sticky note, or in place of “%s”?", names[0], current)
	detail := fmt.Sprintf("Replacing closes “%s”, asking to save it first if it has unsaved changes.", current)
	newLabel := "New Sticky Note"
	if len(names) > 1 {
		message = fmt.Sprintf("Open %d files in new sticky notes, or the first in place of “%s”?", len(names), current)
		detail = fmt.Sprintf("Replacing shows “%s” in place of “%s”, closing it, asking to save it first if it has unsaved changes, and the others in notes of their own.", names[0], current)
		newLabel = "New Sticky Notes"
	}
	r, err := messageDialog(mygo.MessageOptions{
		Parent: w.win, Type: mygo.MessageQuestion, Message: message, Detail: detail,
		Buttons: []string{newLabel, "Replace This Note", "Cancel"}, DefaultButton: 0, CancelButton: 2,
	})
	switch {
	case err != nil:
		return openCancel
	case r.Button == 0:
		return openNewNote
	case r.Button == 1:
		return openReplace
	}
	return openCancel
}

// openInNote opens files from the sticky note of w. Files open already
// show where they are. The others take the place of an empty new
// document, else open as the user chooses (askOpenInNote): the first in
// place of the document the note shows, or each in a new note.
func (w *workspace) openInNote(paths []string) {
	g := w.group()
	var rest, names []string
	for _, p := range paths {
		if o, n := g.find(p); n != nil {
			o.choose(n)
			if o != w {
				o.show()
			}
			continue
		}
		rest, names = append(rest, p), append(names, filepath.Base(p))
	}
	if len(rest) == 0 {
		return
	}
	cur := w.active()
	blank := cur == nil || cur.path == "" && !cur.edited
	current := ""
	if cur != nil {
		current = cur.title()
	}
	last := w // where the next new note goes beside
	work := func() {
		choice := openReplace // an empty document gives its place without asking
		if !blank {
			choice = askOpenInNote(w, names, current)
		}
		if choice == openCancel {
			return
		}
		for i, path := range rest {
			w.later(w.readForOpen(g, path, func(p string, f textfile.File, st textfile.Stamp, err error) {
				if o, n := g.find(p); n != nil { // opened meanwhile
					o.choose(n)
					return
				}
				if err != nil {
					w.showError(fmt.Sprintf("“%s” could not be opened.", filepath.Base(p)), err)
					return
				}
				n := newNote(p, f, st)
				go addRecent(p)
				if i > 0 || choice == openNewNote {
					last = last.noteWith(n)
					return
				}
				w.replaceShown(cur, n)
			}))
		}
	}
	if w.win == nil {
		work() // in tests, which make no windows
	} else {
		go work()
	}
}

// replaceShown shows n in the note of w in place of old, which closes,
// asked to be saved first when it has unsaved changes. When its closing
// is canceled, n goes to a note of its own.
func (w *workspace) replaceShown(old, n *note) {
	w.add(n, true) // an empty document gives its place at once
	if old == nil || old == n || w.indexOf(old) < 0 {
		return
	}
	w.closeTab(old, func(closed bool) {
		if !closed {
			w.stickyNote(n)
			return
		}
		w.choose(n)
	})
}

// stickyBar is the bar of a sticky note, which moves the window: the
// note's name, and buttons for a new note, the pin, the window with tabs
// and closing the note.
func (w *workspace) stickyBar() {
	t := ui.Untrack(ui.Current().Theme)
	ic := stickyIcons()
	ui.Row().Key("sticky-bar").DragWindow().OnWindowDoubleClick(func() {}).ContextMenu(w.colorMenu).
		Style(s.Width(s.Fill), s.Height(t.Space(8)), s.Align(s.Center), s.Gap(t.Space(0.5)),
			s.Padding(0, t.Space(1), 0, t.Space(3)), s.Background(s.Palette.Surface)).
		Children(func() {
			ui.Text(func() string {
				w.ver.Get()
				n := w.active()
				if n == nil {
					return ""
				}
				n.ver.Get()
				if n.edited {
					return n.title() + " •"
				}
				return n.title()
			}).Style(s.Grow(1), s.Shrink(1), s.SingleLine(true), s.FontSize(t.FontSize-1), s.TextColor(s.Palette.TextMuted))
			// A note holding several documents: which it shows, and a menu
			// of them.
			ui.Show(func() bool { w.ver.Get(); return len(w.notes) > 1 }, func() {
				ui.ButtonBase().Key("sticky-docs").Label("Documents in this note").Tooltip(w.keyTip("Documents in this note", "tab.next")).KeepFocus().
					Style(s.Height(t.Space(6)), s.Padding(0, t.Space(1.5)), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius),
						s.Hover(s.Background(s.Palette.SurfaceHover))).
					Children(func() {
						ui.Text(func() string {
							w.ver.Get()
							return fmt.Sprintf("%d/%d", w.cur+1, len(w.notes))
						}).Style(s.FontSize(t.FontSize-2), s.TextColor(s.Palette.TextMuted))
					}).
					Menu(w.documentMenu)
			})
			w.barButton("sticky-new", "New sticky note", func() *ui.SVG { return ic.plus }, nil, w.newStickyNote)
			w.barButton("sticky-color", "Note color", func() *ui.SVG { return ic.color }, nil, nil).Menu(w.colorMenu)
			w.barButton("sticky-pin", "Keep on top", func() *ui.SVG {
				w.ver.Get()
				if w.pinned {
					return ic.pinned
				}
				return ic.pin
			}, func() s.Color {
				w.ver.Get()
				if w.pinned {
					return pinRed
				}
				return s.Palette.TextMuted
			}, func() { w.setPinned(!w.pinned) })
			w.barButton("sticky-window", "Back to tabs", func() *ui.SVG { return ic.window }, nil, w.unstick)
			w.barButton("sticky-close", "Close note", func() *ui.SVG { return ic.close }, nil, func() {
				if w.win != nil {
					w.win.Close()
				}
			})
		})
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border))
}

// barButton is a button of the bar of a sticky note, showing icon in
// color, or the muted text color when color is nil, that runs click
// unless it is nil.
func (w *workspace) barButton(key, label string, icon func() *ui.SVG, color func() s.Color, click func()) ui.Element {
	t := ui.Untrack(ui.Current().Theme)
	if color == nil {
		color = func() s.Color { return s.Palette.TextMuted }
	}
	id := map[string]string{"sticky-new": "file.new", "sticky-pin": "view.on-top", "sticky-window": "view.sticky"}[key]
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(w.keyTip(label, id)).KeepFocus().
		Style(s.Width(t.Space(6.5)), s.Height(t.Space(6.5)), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius),
			s.Hover(s.Background(s.Palette.SurfaceHover))).
		Children(func() {
			ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(color))
		})
	if click != nil {
		b.OnClick(click)
	}
	return b
}

// documentMenu fills m with the documents of the note of w, the one it
// shows checked, and what moves that one out of it.
func (w *workspace) documentMenu(m *ui.Menu) {
	for i, n := range w.notes {
		label := n.title()
		if n.edited {
			label += " •"
		}
		m.Item(label).Radio(i == w.cur).OnClick(func() { w.choose(n) })
	}
	m.Separator()
	n := w.active()
	m.Item("Move to New Note").OnClick(func() { w.stickyNote(n) })
	closeItem := m.Item("Close Document").OnClick(func() { w.closeTab(n, nil) })
	if k := w.firstKey("file.close"); !k.IsZero() {
		closeItem.Shortcut(k.Mods, k.Key)
	}
	m.Separator()
	m.Item("Preferences…").OnClick(func() { w.openPreferences(false) })
}
