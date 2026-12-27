package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A tab can leave its window, as in browsers: dragged out and let go
// past the window's edge, it opens in a window of its own there, or joins
// the window of NotepadGo it was let go over. Dropped on another tab of
// its window, it takes that tab's place. The windows share the session
// and word wrap. Normal windows and sticky notes have separate appearances.

type editorAppearance struct {
	FontSize   float32    `json:"fontSize,omitempty"` // zero means default zoom
	FontFamily string     `json:"fontFamily,omitempty"`
	Paper      paperStyle `json:"paper,omitzero"`
}

// Resolve this on use: a workspace can switch between the two window types.
func (w *workspace) appearance() *editorAppearance {
	g := w.group()
	if w.sticky {
		return &g.sticky
	}
	return &g.normal
}

// Bind to both changes in settings and changes in this window's type.
func (w *workspace) trackedAppearance() *editorAppearance {
	w.group().ver.Get()
	w.ver.Get()
	return w.appearance()
}

// group is the app's windows and what they share. Main thread only.
type group struct {
	reminderTray    *mygo.Tray
	reminders       *reminderRunner
	reminderHistory reminderHistory
	prefs           *preferences
	windows         []*workspace
	focused         *workspace // the window last focused, where menu commands go
	clock           uint64     // counts the focusing of windows (focus)

	session  *session // nil: nothing is kept
	queued   bool     // a session snapshot is due
	seq      uint64   // counts session snapshots
	quitting bool     // the app quits: its windows close, keeping their tabs
	discard  bool     // quit without keeping unsaved changes

	wrap           *bool  // View > Word Wrap for every tab; nil: Markdown only
	newMode        string // File > New Note Mode: modePlain, modeMarkdown or modePaper
	openFoldersIn  string // Files > Open folders in
	outline        *bool  // View > Outline for every window; nil: on
	lineStripes    bool   // View > Alternate Line Colors for every tab
	oddLineColor   string // fill of lines 1, 3, 5…: "", "auto" or a hex color
	evenLineColor  string // fill of lines 2, 4, 6…: "", "auto" or a hex color
	normal, sticky editorAppearance
	backgrounds    backgroundSet
	pictures       map[string]*backgroundPicture
	recentCommands recentCommands
	closedTabs     []closedTab // the last closed at the end (closedtabs.go)
	claims         claims      // what Explorer works on (explorer_claims.go)

	displays string      // the displays the windows are placed on (displaysKey)
	settling *time.Timer // the displays change: displaysSettled is due

	// outlineWidth is how wide the outline is, in every window.
	outlineWidth *ui.Signal[float32]

	// ver counts changes to shared settings for the bindings that show them.
	ver *ui.Signal[uint64]

	// show makes the window of w, at pos when not nil, width by height
	// when not zero. Nil in tests, which make no windows.
	show func(w *workspace, pos *mygo.Point, width, height int)
	// quit quits the app, as File > Exit does. Nil in tests.
	quit func()
}

// notepad is the group of the app's windows. Main thread only.
var notepad *group

func newGroup(s *session) *group {
	defaults := editorAppearance{Paper: defaultPaper()}
	return &group{session: s, normal: defaults, sticky: defaults, openFoldersIn: folderAutomatic, evenLineColor: "auto", pictures: make(map[string]*backgroundPicture), ver: ui.NewSignal[uint64](0), outlineWidth: ui.NewSignal[float32](outlineWidth)}
}

// newWorkspace adds a workspace to g, without its window yet.
func (g *group) newWorkspace() *workspace {
	w := &workspace{g: g, ver: ui.NewSignal[uint64](0), editorFocus: ui.NewSignal[uint64](0)}
	g.windows = append(g.windows, w)
	if g.focused == nil {
		g.focused = w
	}
	return w
}

// group returns the group of w. A workspace made on its own, as in
// tests, is alone in one.
func (w *workspace) group() *group {
	if w.g == nil {
		w.g = newGroup(nil)
		w.g.windows, w.g.focused = []*workspace{w}, w
	}
	return w.g
}

// focus records that w is the window last focused.
func (g *group) focus(w *workspace) {
	g.focused = w
	g.clock++
	w.focusedAt = g.clock
}

// target returns the window last focused.
func (g *group) target() *workspace {
	if g.focused != nil && slices.Contains(g.windows, g.focused) {
		return g.focused
	}
	if len(g.windows) > 0 {
		return g.windows[0]
	}
	return nil
}

// desk returns the window with tabs last focused, which files the system
// opens open in, or nil when every window is a sticky note.
func (g *group) desk() *workspace {
	var d *workspace
	for _, w := range g.windows {
		if !w.sticky && !w.closed && (d == nil || w.focusedAt > d.focusedAt) {
			d = w
		}
	}
	return d
}

// newDesk opens a window with tabs, with an untitled document, which a
// file opened takes the place of.
func (g *group) newDesk() *workspace {
	nw := g.newWorkspace()
	nw.newTab()
	g.focus(nw)
	if g.show != nil {
		g.show(nw, nil, 0, 0)
	}
	return nw
}

// openFiles opens files the system asked to open (Open With in
// Explorer, a file given to another launch, Finder, Open Recent) in the
// window with tabs last focused, or else in a new one, and returns it. A
// sticky note shows one document: it opens files only from its own Open
// and from files dropped on it.
func (g *group) openFiles(paths []string) *workspace {
	t := g.desk()
	if t == nil {
		t = g.newDesk()
	}
	t.open(paths)
	return t
}

// workspaceOf returns the workspace of win, which a menu item acts on, or
// else the window last focused.
func workspaceOf(win *mygo.Window) *workspace {
	if notepad == nil {
		return nil
	}
	for _, w := range notepad.windows {
		if win != nil && w.win == win {
			return w
		}
	}
	return notepad.target()
}

// find returns the window and the note of the file at path, if a tab has
// it.
func (g *group) find(path string) (*workspace, *note) {
	for _, w := range g.windows {
		if n := w.openNote(path); n != nil {
			return w, n
		}
	}
	return nil, nil
}

// redraw shows the changes of what every window shows alike.
func (g *group) redraw() {
	g.ver.Update(inc)
	for _, w := range g.windows {
		w.invalidate()
	}
}

// anyEdited reports whether a tab has unsaved changes.
func (g *group) anyEdited() bool {
	return slices.ContainsFunc(g.windows, func(w *workspace) bool {
		return slices.ContainsFunc(w.notes, func(n *note) bool { return n.edited })
	})
}

// moveTab puts the tab of n, of w, at index i.
func (w *workspace) moveTab(n *note, i int) {
	j := w.indexOf(n)
	if j < 0 || i < 0 || i >= len(w.notes) || i == j {
		return
	}
	w.notes = slices.Insert(slices.Delete(w.notes, j, j+1), i, n)
	w.choose(n)
}

// detach takes the tab of n out of w, asking nothing, as it goes to
// another window. A window left without tabs closes, unless it has a
// folder open: it keeps that, with an untitled document.
func (w *workspace) detach(n *note) {
	i := w.indexOf(n)
	if i < 0 {
		return
	}
	w.notes = slices.Delete(w.notes, i, i+1)
	if i < w.cur || w.cur >= len(w.notes) {
		w.cur = max(0, w.cur-1)
	}
	w.reveal = true
	if len(w.notes) == 0 {
		if w.folder != nil && w.folder.root != "" && !w.sticky {
			w.newTab()
			return
		}
		w.dispose()
		return
	}
	w.redraw()
}

// dispose takes w out of its group and closes its window.
func (w *workspace) dispose() {
	g := w.group()
	g.windows = slices.DeleteFunc(g.windows, func(o *workspace) bool { return o == w })
	if g.focused == w {
		g.focused = nil
	}
	w.closed = true
	if w.folder != nil {
		w.folder.stop()
	}
	if w.win != nil {
		w.win.Close()
	}
	g.touch()
}

// moveTo moves the tab of n to the window of dst, which comes to the
// front.
func (w *workspace) moveTo(n *note, dst *workspace) {
	if dst == w || w.indexOf(n) < 0 {
		return
	}
	w.detach(n)
	dst.add(n, true)
	dst.group().focus(dst)
	if dst.win != nil {
		dst.win.Show()
		dst.win.Focus()
	}
}

// tearPointer is where the pointer is, about, in a window a tab was torn
// out into: over the start of its title bar.
var tearPointer = mygo.Point{X: 80, Y: 16}

// dragMissed follows a tab let go over nothing that takes it, at at in
// the window's coordinates: past the window's edge, it tears out.
func (w *workspace) dragMissed(n *note, at ui.Point) {
	var size ui.Rect
	if w.root.Valid() {
		size = w.root.Bounds()
	}
	if at.X >= 0 && at.Y >= 0 && at.X <= size.W && at.Y <= size.H {
		return // within the window
	}
	pt := mygo.Point{X: int(at.X), Y: int(at.Y)}
	if w.win != nil {
		cb := w.win.ContentBounds()
		pt.X += cb.X
		pt.Y += cb.Y
	}
	w.tearOut(n, pt)
}

// tearOut moves the tab of n to the window at pt, in screen
// coordinates, or else to a new window there. The only tab of its window
// takes the window there instead.
func (w *workspace) tearOut(n *note, pt mygo.Point) {
	g := w.group()
	if dst := g.windowAt(pt, w); dst != nil {
		w.moveTo(n, dst)
		return
	}
	if len(w.notes) == 1 {
		if w.win != nil {
			w.win.SetPosition(pt.X-tearPointer.X, pt.Y-tearPointer.Y)
		}
		return
	}
	w.newWindowWith(n, &mygo.Point{X: pt.X - tearPointer.X, Y: pt.Y - tearPointer.Y}, false)
}

// newWindowWith moves the tab of n to a new window, at pos, as large as
// the window of w, or to a new sticky note.
func (w *workspace) newWindowWith(n *note, pos *mygo.Point, sticky bool) *workspace {
	g := w.group()
	width, height := 0, 0
	if sticky {
		width, height = stickyWidth, stickyHeight
	} else if w.win != nil {
		width, height = w.win.Size()
	}
	nw := g.newWorkspace()
	nw.sticky = sticky
	nw.color = w.noteColorOf()
	w.detach(n)
	nw.add(n, false)
	g.focus(nw)
	if g.show != nil {
		g.show(nw, pos, width, height)
	}
	g.touch()
	return nw
}

// moveToNewWindow moves the tab of n to a new window, beside w's.
func (w *workspace) moveToNewWindow(n *note) {
	if len(w.notes) > 1 {
		w.newWindowWith(n, w.cascade(), false)
	}
}

// newWindow opens a window with an untitled document, beside w's.
func (w *workspace) newWindow() {
	w.blankWindow()
}

func (w *workspace) blankWindow() *workspace {
	g := w.group()
	width, height := 0, 0
	if w.win != nil {
		width, height = w.win.Size()
	}
	nw := g.newWorkspace()
	nw.newTab()
	g.focus(nw)
	if g.show != nil {
		g.show(nw, w.cascade(), width, height)
	}
	return nw
}

// cascade is where a window opened from w's goes: a little below and to
// the right of it.
func (w *workspace) cascade() *mygo.Point {
	if w.win == nil {
		return nil
	}
	x, y := w.win.Position()
	return &mygo.Point{X: x + 32, Y: y + 32}
}

// windowAt returns the window of g, other than except, at pt in screen
// coordinates.
func (g *group) windowAt(pt mygo.Point, except *workspace) *workspace {
	for _, o := range g.windows {
		// A sticky note shows one document and takes no tab.
		if o == except || o.sticky || o.win == nil || !o.win.IsVisible() || o.win.IsMinimized() {
			continue
		}
		b := o.win.Bounds()
		if pt.X >= b.X && pt.X < b.X+b.Width && pt.Y >= b.Y && pt.Y < b.Y+b.Height {
			return o
		}
	}
	return nil
}

// closing decides whether the window may close. Quitting, or closing the
// last window, which quits, keeps the tabs for the next launch; so does
// closing the last window with tabs while sticky notes are open, which
// quits as File > Exit does, the notes kept too. Closing one of several
// windows with tabs, or a sticky note, closes its tabs, asking first to
// save what they hold unsaved, as closing them one by one does.
func (w *workspace) closing(e *mygo.CloseEvent) {
	g := w.group()
	switch {
	case w.closed || g.quitting:
	case len(g.windows) == 1 && g.prefs != nil && g.prefs.window != nil && g.quit != nil:
		e.PreventDefault()
		g.quit()
	case len(g.windows) > 1 && !w.sticky && !g.otherDesk(w):
		e.PreventDefault()
		if g.quit != nil {
			g.quit()
		}
	case len(g.windows) > 1:
		e.PreventDefault()
		w.closeWindow()
	default:
		g.keep(e, w)
	}
}

// otherDesk reports whether a window with tabs other than w is open.
func (g *group) otherDesk(w *workspace) bool {
	return slices.ContainsFunc(g.windows, func(o *workspace) bool { return o != w && !o.sticky && !o.closed })
}

// closeWindow closes the tabs of w, one after the other, then its window,
// unless one is canceled.
func (w *workspace) closeWindow() {
	var next func(rest []*note)
	next = func(rest []*note) {
		if len(rest) == 0 {
			w.dispose()
			return
		}
		w.closeTab(rest[0], func(closed bool) {
			if closed {
				next(rest[1:])
			}
		})
	}
	next(slices.Clone(w.notes))
}
