package app

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A window can hold several workspaces, each with its own tabs, folder and
// searches, and shows one of them: a bar at its left has a button for each.
// The bar shows once there are two. Buttons are dragged as tabs are: onto
// one another to change their order, out of the window for one of their own,
// or onto another window to join it. A folder opened beside other work gets a
// workspace of its own (folderWindow), so that many folders need not many
// windows. A sticky note is always alone in its window.

// railWidth is the width of the bar of workspaces, its edge included.
const railWidth = 65

// frame is a window of the system, and what its workspaces share. A
// workspace embeds the one it is in: w.win is the window it shows in, or
// would. Which workspaces it holds is told by the group alone (spaces).
type frame struct {
	win    *mygo.Window // nil in tests
	places []place      // where the window was, by displays, the last first (placement.go)
	// returning: the window, minimized or full screen as the displays
	// changed, goes to its place on them once it no longer is.
	returning bool
	pinned    bool       // the window stays above other windows
	root      ui.Element // the window's content

	// What the window shows of the tab shown.
	title  string
	edited bool
	file   string

	showing *workspace // the workspace it shows; read it with group.front
	// moves counts the changes of which workspaces it holds and shows.
	moves *ui.Signal[uint64]
}

func newFrame() *frame { return &frame{moves: ui.NewSignal[uint64](0)} }

// spaces are the workspaces of f, in the order of its bar.
func (g *group) spaces(f *frame) []*workspace {
	var list []*workspace
	for _, w := range g.windows {
		if w.frame == f {
			list = append(list, w)
		}
	}
	return list
}

// front is the workspace f shows, nil when it holds none any more.
func (g *group) front(f *frame) *workspace {
	list := g.spaces(f)
	if slices.Contains(list, f.showing) {
		return f.showing
	}
	if len(list) > 0 {
		return list[0]
	}
	return nil
}

// frames are the windows of the system, in the order they were made.
func (g *group) frames() []*frame {
	var list []*frame
	for _, w := range g.windows {
		if !slices.Contains(list, w.frame) {
			list = append(list, w.frame)
		}
	}
	return list
}

// fronts reports whether the window of w shows it.
func (w *workspace) fronts() bool { return w.group().front(w.frame) == w }

// shared reports whether the window of w holds other workspaces too.
func (w *workspace) shared() bool { return len(w.group().spaces(w.frame)) > 1 }

// beside is the workspace the window of w shows once w leaves it: the next
// one, or else the one before. It is nil when w is alone there.
func (w *workspace) beside() *workspace {
	list := w.group().spaces(w.frame)
	i := slices.Index(list, w)
	switch {
	case i < 0 || len(list) < 2:
		return nil
	case i+1 < len(list):
		return list[i+1]
	}
	return list[i-1]
}

// bring has the window of w show it.
func (w *workspace) bring() {
	if w.showing != w {
		w.showing = w
		w.moves.Update(inc)
		w.invalidate()
	}
}

// leave gives w a window of its own, which is not made yet. The one it was
// in shows the workspace beside it.
func (w *workspace) leave() {
	next := w.beside()
	if next == nil {
		return
	}
	fronted, old := w.fronts(), w.frame
	own := newFrame()
	own.win = old.win // until its own is made: what runs off the main thread comes back through it (later)
	w.frame = own
	if fronted {
		old.showing = next
	}
	old.moves.Update(inc)
	next.invalidate()
}

// enter moves w to the window f, which doesn't show it yet. The one it was in
// shows the workspace beside it, or closes when it holds no other.
func (w *workspace) enter(f *frame) {
	was, alone := w.frame, !w.shared()
	if !alone {
		w.leave()
	}
	w.frame = f
	if alone {
		for _, o := range w.group().windows {
			if o.home == was {
				o.home = f // a note made of one of its workspaces
			}
		}
		if was.win != nil {
			was.win.Close() // it holds nothing now
		}
	}
	f.moves.Update(inc)
}

// join moves w to the window of dst, last in its bar.
func (w *workspace) join(dst *workspace) {
	g := w.group()
	w.enter(dst.frame)
	g.windows = append(slices.DeleteFunc(g.windows, func(o *workspace) bool { return o == w }), w)
	g.touch()
}

// moveSpace gives w the place of onto in the bar of their window.
func (g *group) moveSpace(w, onto *workspace) {
	list := g.spaces(w.frame)
	i, j := slices.Index(list, w), slices.Index(list, onto)
	if i < 0 || j < 0 || i == j {
		return
	}
	list = slices.Insert(slices.Delete(list, i, i+1), j, w)
	for k, o := range g.windows {
		if o.frame == w.frame {
			g.windows[k], list = list[0], list[1:]
		}
	}
	w.moves.Update(inc)
	w.invalidate()
	g.touch()
}

// tearSpace moves w to the window at pt, in screen coordinates, or else to a
// new window there.
func (w *workspace) tearSpace(pt mygo.Point) {
	if dst := w.group().windowAt(pt, w); dst != nil {
		w.join(dst)
		w.show()
		return
	}
	w.moveToOwnWindow(&mygo.Point{X: pt.X - tearPointer.X, Y: pt.Y - tearPointer.Y})
}

// blank reports whether w holds nothing: no folder, and one untitled
// document without text.
func (w *workspace) blank() bool {
	x := w.explorer()
	if x.root != "" || len(w.notes) > 1 {
		return false
	}
	n := w.active()
	return n == nil || n.path == "" && !n.edited && !n.saving && !n.closing && n.code.Buffer.Len() == 0
}

// asks reports whether w may be asking something in a dialog of its window,
// which has to stay for that.
func (w *workspace) asks() bool {
	return showsDialog(w.win) || w.explorer().asking || slices.ContainsFunc(w.notes, func(n *note) bool { return n.closing || n.saving })
}

// mergeable are the windows with tabs other than that of w, which holds what
// they do once merged. One that is asking something is left.
func (w *workspace) mergeable() []*frame {
	g := w.group()
	return slices.DeleteFunc(g.frames(), func(f *frame) bool {
		return f == w.frame || slices.ContainsFunc(g.spaces(f), func(o *workspace) bool { return o.sticky || o.asks() })
	})
}

// mergeWindows moves the workspaces of the other windows to that of w, which
// goes on showing w. Those that hold nothing close. Sticky notes stay.
func (w *workspace) mergeWindows() {
	g := w.group()
	if w.sticky {
		if w = g.desk(); w == nil {
			return
		}
	}
	for _, f := range w.mergeable() {
		for _, o := range g.spaces(f) {
			// Paper or a picture is kept, as the session does, and so is what
			// a file or folder still being read opens in.
			if n := o.active(); o.blank() && o.explorer().giveUp == nil && o.opening.Load() == 0 && (n == nil || !n.paper && n.backgrounds == (backgroundSet{})) {
				o.dispose()
				continue
			}
			o.join(w)
		}
	}
	w.show()
	syncMenus(w.active())
}

// newSpace adds a workspace with an untitled document to the window of w,
// which shows it. A folder can take a while to open: when the user went on to
// another window meanwhile, that one stays the one last focused.
func (w *workspace) newSpace() *workspace {
	g := w.group()
	nw := g.newWorkspace()
	nw.frame = w.frame
	nw.newTab()
	if t := g.target(); t == nil || t.frame == w.frame {
		g.focus(nw)
	} else {
		nw.bring()
	}
	g.touch()
	return nw
}

// newWorkspace is File > New Workspace. From a sticky note, it goes to the
// window with tabs last focused.
func (w *workspace) newWorkspace() {
	if w.sticky {
		d := w.group().desk()
		if d == nil {
			w.group().newDesk()
			return
		}
		d.newSpace().show()
		return
	}
	w.newSpace()
}

// cycleSpace shows the next workspace of the window, or the previous for d
// -1, going round.
func (w *workspace) cycleSpace(d int) {
	g := w.group()
	list := g.spaces(w.frame)
	if k := len(list); k > 1 {
		g.focus(list[((slices.Index(list, w)+d)%k+k)%k])
	}
}

// closeSpace closes the tabs of w, asking to save as closing them one by one
// does, then w. Alone in its window, it stays: closing that is another
// command.
func (w *workspace) closeSpace() {
	if w.shared() {
		w.closeAll(nil)
	}
}

// checkSpaceMenus enables the menu items that need several workspaces.
func (w *workspace) checkSpaceMenus() {
	on := w.shared()
	enable("close-workspace", on)
	enable("next-workspace", on)
	enable("previous-workspace", on)
	d := w.group().desk()
	enable("merge-windows", d != nil && w.group().otherDesk(d))
}

// moveToOwnWindow moves w, with its tabs and folder, to a window of its own,
// at the point at.
func (w *workspace) moveToOwnWindow(at *mygo.Point) {
	if !w.shared() {
		return
	}
	g := w.group()
	width, height := 0, 0
	if w.win != nil {
		width, height = w.win.Size()
	}
	w.leave()
	g.focus(w)
	if g.show != nil {
		g.show(w, at, width, height)
	}
	g.touch()
}

// ---- Names ----

// label is the name of w on its button: its folder's, or Drafts.
func (w *workspace) label() string {
	if root := w.rootShown(); root != "" {
		return folderName(root)
	}
	if k := w.draftNumber(); k > 1 {
		return fmt.Sprintf("Drafts %d", k)
	}
	return "Drafts"
}

// draftNumber tells w from other workspaces without a folder. It stays as
// their buttons are dragged about.
func (w *workspace) draftNumber() int {
	taken := func(k int) bool {
		return slices.ContainsFunc(w.group().windows, func(o *workspace) bool {
			return o != w && o.draft == k && (o.folder == nil || o.folder.root == "")
		})
	}
	if w.draft == 0 || taken(w.draft) {
		for w.draft = 1; taken(w.draft); {
			w.draft++
		}
	}
	return w.draft
}

// rootShown is the folder of w, "" for none, for bindings to follow.
func (w *workspace) rootShown() string {
	x := w.explorer()
	x.ver.Get()
	return x.root
}

// whereabouts tells where w is, as o sees it: "Other window", or the name of
// its workspace when they share one.
func (w *workspace) whereabouts(o *workspace) string {
	if w.frame == o.frame {
		return "Workspace " + w.label()
	}
	return "Other window"
}

// initials are the one or two letters that stand for name: those its first
// two words start with, or the first two of its only one.
func initials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var out []rune
	switch len(words) {
	case 0:
		out = []rune(name)
	case 1:
		out = []rune(words[0])
	default:
		out = []rune{[]rune(words[0])[0], []rune(words[1])[0]}
	}
	return strings.ToUpper(string(out[:min(len(out), 2)]))
}

// ---- The bar ----

// draftsIcon stands for a workspace without a folder.
var draftsIcon = sync.OnceValue(func() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path d="M3 13l.7-2.9 6.9-6.9a1.2 1.2 0 0 1 1.7 0l.5.5a1.2 1.2 0 0 1 0 1.7l-6.9 6.9L3 13ZM9.6 4.2l2.2 2.2" fill="none" stroke="#000" stroke-width="1.2" stroke-linejoin="round" stroke-linecap="round"/></svg>`))
})

// railWide is how much of the width of the window the bar takes, for
// bindings to follow.
func (w *workspace) railWide() float32 {
	w.moves.Get()
	if w.shared() {
		return railWidth
	}
	return 0
}

// rail makes the bar of the workspaces of f.
func (g *group) rail(f *frame) {
	t := ui.Untrack(ui.Current().Theme)
	// A button dropped past the others goes last.
	ui.Row().Key("workspace-bar").Label("Workspaces").Role(ui.RoleNavigation).
		OnDrop(func(w *workspace, _ ui.Point) {
			if list := g.spaces(f); len(list) > 0 {
				g.moveSpace(w, list[len(list)-1])
			}
		}).
		Style(s.Width(railWidth), s.Height(s.Fill), s.NoShrink(true), s.Background(s.Palette.Surface)).Children(func() {
		ui.ScrollView().Key("workspace-scroll").Scrollbars(false).Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1)), s.Padding(t.Space(1.5), 0)).Children(func() {
				ui.For(func() []*workspace { f.moves.Get(); return g.spaces(f) },
					func(o *workspace) *workspace { return o }, g.railButton)
				ui.ButtonBase().Key("add-workspace").Label("Add workspace").Tooltip("Open a folder or add a workspace").KeepFocus().
					Style(s.Width(t.Space(8)), s.Height(t.Space(8)), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius),
						s.Hover(s.Background(s.Palette.SurfaceHover))).
					Children(func() { ui.Text("+").Style(s.FontSize(t.FontSize+3), s.TextColor(s.Palette.TextMuted)) }).
					Menu(func(m *ui.Menu) {
						if w := g.front(f); w != nil {
							m.Item("Open Folder…").OnClick(w.openFolderDialog)
							m.Item("New Workspace").OnClick(w.newWorkspace)
						}
					})
			})
		})
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border))
	})
}

// railButton makes the button of w: the letters of its name over the name,
// and a dot while one of its tabs has unsaved changes. A middle click closes
// it, as it does a tab.
func (g *group) railButton(w *workspace) {
	t := ui.Untrack(ui.Current().Theme)
	hovered := ui.NewSignal(false)
	over := ui.NewSignal(false) // another button is dragged over it
	on := ui.NewMemo(func() bool { w.moves.Get(); return w.fronts() })
	name := func() string { w.moves.Get(); return w.label() }
	unsaved := ui.NewMemo(func() bool {
		w.ver.Get()
		found := false
		for _, n := range w.notes { // each is followed
			n.ver.Get()
			found = found || n.edited
		}
		return found
	})
	tip := func() string {
		w.ver.Get()
		tabs := "1 tab"
		if k := len(w.notes); k != 1 {
			tabs = fmt.Sprintf("%d tabs", k)
		}
		if root := w.rootShown(); root != "" {
			return root + " · " + tabs
		}
		return "No folder · " + tabs
	}
	ink := func() s.Color {
		if on.Get() || hovered.Get() {
			return s.Palette.Text
		}
		return s.Palette.TextMuted
	}
	ui.ButtonBase().Key("workspace").KeepFocus().Tooltip(tip).
		Label(func() string {
			l := name()
			if on.Get() {
				l += ", shown"
			}
			if unsaved.Get() {
				l += ", unsaved changes"
			}
			return l
		}).
		Style(s.Width(railWidth-9), s.NoShrink(true), s.Direction(s.Vertical), s.Align(s.Center), s.Gap(t.Space(0.5)),
			s.Padding(t.Space(1.5), t.Space(0.5), t.Space(1)), s.Radius(t.Radius), s.TextColor(ink),
			s.Background(func() s.Color {
				switch {
				case over.Get():
					return s.Palette.Accent.Alpha(0.18)
				case on.Get():
					return s.Palette.Background
				case hovered.Get():
					return s.Palette.SurfaceHover
				}
				return s.Transparent
			})).
		OnHover(hovered.Set).
		OnClick(func() { g.focus(w) }).
		Drag(w).
		OnDragOver(func(v *workspace, in bool) { over.Set(in && v != w) }).
		OnDrop(func(v *workspace, _ ui.Point) {
			over.Set(false)
			g.moveSpace(v, w)
		}).
		OnDragMissed(func(at ui.Point) {
			if pt, out := w.outside(at); out {
				w.tearSpace(pt)
			}
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 2 {
				w.closeSpace()
			}
		}).
		ContextMenu(func(m *ui.Menu) {
			m.Item("Move to New Window").OnClick(func() { w.moveToOwnWindow(w.cascade()) })
			m.Item("Close Workspace").OnClick(w.closeSpace)
		}).
		Children(func() {
			ui.Row().Style(s.Width(t.Space(8)), s.Height(t.Space(7)), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius-2),
				s.Background(func() s.Color {
					if on.Get() {
						return s.Palette.Accent.Alpha(0.2)
					}
					return s.Palette.Border.Alpha(0.6)
				})).Children(func() {
				ui.Show(func() bool { return w.rootShown() != "" }, func() {
					ui.Text(func() string { return initials(name()) }).Style(s.FontSize(t.FontSize-1), s.FontWeight(s.Semibold))
				}, func() {
					ui.Icon(draftsIcon()).Style(s.Width(t.FontSize+2), s.Height(t.FontSize+2))
				})
			})
			ui.Text(name).Style(s.MaxWidth(s.Percent(100)), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(t.FontSize-3))
			ui.Show(unsaved, func() {
				ui.Text("●").Style(s.Position(s.Absolute), s.Top(1), s.Right(4), s.FontSize(t.FontSize-4))
			})
		})
}
