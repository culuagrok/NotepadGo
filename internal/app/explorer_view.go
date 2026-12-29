package app

import (
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// explorerIcons are the icons of Explorer, drawn in the color of the text.
var explorerIcons = sync.OnceValue(func() (ic struct{ folder, opened, file, link, refresh, close *ui.SVG }) {
	svg := func(body string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">` + body + `</svg>`))
	}
	const line = `fill="none" stroke="#000" stroke-width="1.2" stroke-linejoin="round" stroke-linecap="round"/>`
	const folder = `M1.8 12.2V4.3c0-.6.4-1 1-1h3.1l1.5 1.6h5.8c.6 0 1 .4 1 1v6.3c0 .6-.4 1-1 1H2.8c-.6 0-1-.4-1-1Z`
	const page = `<path d="M4 1.9h5l3.2 3.2v8.2c0 .5-.3.8-.8.8H4c-.5 0-.8-.3-.8-.8V2.7c0-.5.3-.8.8-.8Z" ` + line
	ic.folder = svg(`<path d="` + folder + `" fill="#000" fill-opacity=".22" stroke="#000" stroke-width="1.2" stroke-linejoin="round"/>`)
	ic.opened = svg(`<path d="M1.8 12.4V4.3c0-.6.4-1 1-1h3.1l1.5 1.6h5c.6 0 1 .4 1 1v1.2M1.8 12.4l1.9-4.7c.1-.4.5-.6.9-.6h9.1c.5 0 .9.5.7 1l-1.5 4.4c-.1.4-.5.7-.9.7H2.6c-.5 0-.8-.4-.8-.8Z" ` + line)
	ic.file = svg(page + `<path d="M9 2v3.1h3.1" ` + line)
	ic.link = svg(page + `<path d="M5.8 11.2l3.6-3.6M6.6 7.5h2.9v2.9" ` + line)
	ic.refresh = svg(`<path d="M13 8a5 5 0 1 1-1.6-3.7M13 2.2v2.9h-2.9" ` + line)
	ic.close = svg(`<path d="M4.5 4.5l7 7M11.5 4.5l-7 7" ` + line)
	return ic
})

// explorerSplit makes the window's Explorer at the left of what doc makes.
// The two stay made while it hides, so that the editor keeps its focus,
// selection and scroll.
func (w *workspace) explorerSplit(doc func()) {
	x := w.explorer()
	c := ui.Current()
	// The window shows: from here, folders are read off the main thread. Reads
	// begun in a window this one takes the place of (setSticky) are lost. A
	// folder still opening goes on, whichever workspace shows meanwhile.
	x.stopReads()
	x.asking = false
	mount := new(byte)
	x.mount, x.post, x.toast = mount, c.Post, c.Toast
	ui.OnCleanup(func() {
		if x.mount == mount {
			x.stopReads()
			x.mount, x.post, x.toast = nil, nil, nil
		}
	})
	outlined := func() bool {
		w.ver.Get()
		n := w.active()
		return n != nil && n.hasOutline()
	}
	docMin := func() float32 {
		if outlined() {
			return editorMinWidth + outlineMinWidth
		}
		return editorMinWidth
	}
	size := c.Size()
	room := func() bool { return size.Get().Width-w.railWide() >= explorerMinWidth+docMin() }
	shows := ui.NewMemo(func() bool {
		w.ver.Get()
		x.ver.Get()
		return !w.sticky && x.root != "" && x.shown && room()
	})
	ui.Watch(room, func(ok, _ bool) { x.room = ok })
	ui.Watch(shows.Get, func(on, was bool) {
		if was && !on && x.focused {
			w.focusEditor()
		}
	})
	split := ui.Split(x.width, func() {
		ui.Show(func() bool { x.ver.Get(); return x.root != "" }, func() { x.view(shows.Get) })
	}, doc)
	split.Label("Explorer width").Reset(explorerWidth).Collapsed(func() bool { return !shows.Get() }).
		Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
	ui.Watch(docMin, func(least, _ float32) {
		split.Limits(ui.SplitLimits{FirstMin: explorerMinWidth, FirstMax: explorerMaxWidth, SecondMin: least})
	})
	ui.Watch(x.width.Get, func(v, was float32) {
		if was != 0 && v != was {
			w.touch()
		}
	})
	// A folder expanded is read.
	ui.Watch(func() string {
		dirs := x.open.Keys()
		slices.Sort(dirs)
		return strings.Join(dirs, "\n")
	}, func(string, string) { x.sync() })
	x.nameDialogView()
}

// view makes the pane: the folder's name and buttons, then its tree, or
// why it can't be read.
func (x *explorer) view(shows func() bool) {
	w := x.w
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ic := explorerIcons()
	root := func() string { x.ver.Get(); return x.root }
	button := func(key, label string, tip func() string, icon *ui.SVG, click func()) {
		ui.ButtonBase().Key(key).Label(label).Tooltip(tip).KeepFocus().
			Style(s.Width(t.Space(6)), s.Height(t.Space(6)), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius-2),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover))).
			Children(func() { ui.Icon(icon).Style(s.Width(t.FontSize), s.Height(t.FontSize)) }).
			OnClick(click)
	}
	pane := ui.Column().Key("explorer").Label("Explorer").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Background(s.Palette.Surface)).
		ContextMenu(func(m *ui.Menu) { x.rootMenu(m, c) }).
		OnKey(func(k ui.KeyEvent) bool {
			if k.Key != ui.KeyEscape || k.Mods != 0 {
				return false
			}
			w.focusEditor()
			return true
		})
	ui.Watch(pane.FocusWithin, func(on, _ bool) { x.focused = on })
	ui.OnCleanup(func() { x.focused = false })
	pane.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(t.Space(0.5)), s.Padding(t.Space(1), t.Space(1), t.Space(1), t.Space(3))).Children(func() {
			ui.Text(func() string { return folderName(root()) }).Tooltip(root).
				Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(t.FontSize-1), s.FontWeight(s.Semibold))
			button("explorer-refresh", "Refresh", func() string { return "Refresh" }, ic.refresh, x.refresh)
			button("explorer-hide", "Hide Explorer", w.keyTip("Hide Explorer", "view.explorer"), ic.close, func() {
				if x.shown {
					w.toggleExplorer()
				}
			})
		})
		ui.Show(func() bool { return isVolumeRoot(root()) }, func() {
			ui.Text("Searches leave out files here, as this is a whole drive. Open a folder in it to search its files.").
				Style(s.NoShrink(true), s.Padding(0, t.Space(3), t.Space(1.5)), s.FontSize(t.FontSize-2), s.TextColor(s.Palette.TextMuted))
		})
		ui.DynamicOn(func() bool {
			x.ver.Get()
			d := x.dirs[x.root]
			return d != nil && d.err != nil
		}, func(failed bool) {
			if failed {
				x.failedView(t)
			} else {
				x.tree(c, t, shows)
			}
		})
	})
}

// failedView tells that the folder of the window can't be read, and what can
// be done about it.
func (x *explorer) failedView(t *ui.Theme) {
	w := x.w
	x.takeFocus = false
	state := func() *dirState { x.ver.Get(); return x.dirs[x.root] }
	small := s.Of(s.FontSize(t.FontSize-1), s.Width(s.Fill))
	ui.Column().Key("explorer-failed").Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Padding(t.Space(1), t.Space(3))).Children(func() {
		ui.Text("This folder could not be read.").Style(small, s.FontWeight(s.Medium))
		ui.Text(func() string { x.ver.Get(); return x.root }).Style(small, s.TextColor(s.Palette.TextMuted))
		ui.Text(func() string {
			if d := state(); d != nil && d.seq != 0 {
				return "Trying again…"
			} else if d != nil && d.err != nil {
				return plainError(d.err)
			}
			return ""
		}).Role(ui.RoleStatus).Style(small, s.TextColor(s.Palette.TextMuted))
		wide := s.Width(s.Fill)
		ui.PrimaryButton("Retry").Style(wide).OnClick(x.refresh)
		ui.Button("Open Folder…").Style(wide).OnClick(w.openFolderDialog)
		ui.Button("Close Folder").Style(wide).OnClick(w.closeFolder)
	})
}

// tree makes the tree of the folder.
func (x *explorer) tree(c *ui.Context, t *ui.Theme, shows func() bool) {
	w := x.w
	ic := explorerIcons()
	active := ui.NewMemo(func() string {
		w.ver.Get()
		n := w.active()
		if n == nil {
			return ""
		}
		n.ver.Get()
		if n.path == "" {
			return ""
		}
		return pathKey(n.path)
	})
	// The tree follows the tab shown, and catches up once it shows itself.
	type tab struct {
		root, path string
		on         bool
	}
	ui.Watch(func() tab { x.ver.Get(); return tab{x.root, active.Get(), shows()} }, func(v, _ tab) {
		if v.on {
			x.follow(v.path)
		}
	})
	keys := ui.NewSignal(false) // the tree has the keyboard
	roots := func() []treeItem {
		x.ver.Get()
		if x.root == "" {
			return nil
		}
		return x.childRows(x.root)
	}
	pressed := false // the menu opens where the pointer pressed
	row := func(it treeItem, r ui.TreeRow) {
		el := r.Element()
		lit := func() bool { return r.Selected() && keys.Get() }
		muted := func() s.Color {
			if lit() {
				return s.Palette.AccentText
			}
			return s.Palette.TextMuted
		}
		label := s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(t.FontSize-1))
		if it.kind >= kindLoading {
			ui.Text(it.name).Style(label, s.TextColor(muted))
			if it.kind == kindFailed {
				el.Tooltip("Try again").OnClick(func() { x.activate(it) })
				ui.Text("Retry").Style(s.NoShrink(true), s.FontSize(t.FontSize-1), s.FontWeight(s.Medium), s.TextColor(func() s.Color {
					if lit() {
						return s.Palette.AccentText
					}
					return s.Palette.Accent
				}))
			}
			return
		}
		el.Tooltip(it.path).ContextMenu(func(m *ui.Menu) { pressed = false; x.entryMenu(m, c, it) }).
			OnMenuPress(func(ui.Point) { x.chosen.Set(it.path) }).
			OnClick(func() { x.activate(it) })
		icon := func() *ui.SVG {
			switch {
			case it.kind == kindLink:
				return ic.link
			case it.kind == kindFile:
				return ic.file
			case r.Expanded():
				return ic.opened
			}
			return ic.folder
		}
		ui.Icon(icon).Style(s.Width(t.FontSize+1), s.Height(t.FontSize+1), s.NoShrink(true), s.TextColor(muted))
		key := pathKey(it.path)
		on := func() bool { return it.kind != kindDir && active.Get() == key }
		// By weight alone: the accent goes gray with the window, as if the
		// file couldn't be opened.
		ui.Text(it.name).Style(label,
			s.FontWeight(func() s.Weight {
				if on() {
					return s.Semibold
				}
				return s.Weight(400)
			}),
			s.TextColor(func() s.Color {
				if lit() {
					return s.Palette.AccentText
				}
				return s.Palette.Text
			}))
	}
	tree := ui.Tree(roots, func(it treeItem) string { return it.path }, x.kids, row).
		Select(x.chosen).Expanded(x.open).Indent(12).
		RowLabel(func(it treeItem) string { return it.name }).
		RowHeight(max(24, t.FontSize*1.5+4)).
		RowStyle(s.Of(s.Hover(s.Background(s.Palette.SurfaceHover)))).
		Label("Files").
		Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(0, t.Space(1), t.Space(1)))
	tree.OnKey(func(k ui.KeyEvent) bool {
		if k.Key != ui.KeyEnter || k.Mods != 0 {
			return false
		}
		if it, ok := x.chosenRow(); ok {
			x.activate(it)
		}
		return true
	})
	// The menu key opens the menu of the row the keys are on, a press past
	// the rows that of the folder.
	tree.OnMenuPress(func(ui.Point) { pressed = true })
	tree.Element.ContextMenu(func(m *ui.Menu) {
		it, ok := x.chosenRow()
		if ok && !pressed && it.kind < kindLoading {
			x.entryMenu(m, c, it)
		} else {
			x.rootMenu(m, c)
		}
		pressed = false
	})
	ui.Watch(tree.Focused, func(on, _ bool) { keys.Set(on) })
	later := func(fn func()) {
		c.Post(func() {
			if tree.Valid() {
				fn()
			}
		})
	}
	type want struct {
		turn uint64
		on   bool
	}
	ui.Watch(func() want { return want{x.focusTree.Get(), shows()} }, func(v, _ want) {
		if x.takeFocus && v.on {
			later(func() {
				if x.takeFocus {
					x.takeFocus = false
					if _, ok := x.chosenRow(); !ok {
						if rows := x.rows(); len(rows) > 0 {
							x.chosen.Set(rows[0].path)
						}
					}
					tree.Focus()
				}
			})
			return
		}
		x.takeFocus = false
	})
	ui.Watch(x.scroll.Get, func(v, was uint64) {
		if v == was {
			return
		}
		later(func() {
			if i := slices.IndexFunc(x.rows(), func(it treeItem) bool { return it.path == x.chosen.Peek() }); i >= 0 {
				tree.ScrollTo(i, 0)
			}
		})
	})
}

// chosenRow is the row the keys are on.
func (x *explorer) chosenRow() (treeItem, bool) {
	rows := x.rows()
	if i := slices.IndexFunc(rows, func(it treeItem) bool { return it.path == x.chosen.Peek() }); i >= 0 {
		return rows[i], true
	}
	return treeItem{}, false
}

// activate does what a click on a row, or Enter, does: a folder expands or
// collapses, and a file opens, or shows where it is open.
func (x *explorer) activate(it treeItem) {
	switch it.kind {
	case kindDir:
		x.setOpen(it.path, !x.open.PeekHas(it.path))
	case kindFailed:
		x.load(parentOf(it.path))
	case kindFile, kindLink:
		x.openEntry(it)
	}
}

// setOpen expands the folder at path or collapses it.
func (x *explorer) setOpen(path string, open bool) {
	if cur := x.chosen.Peek(); !open && cur != path && within(path, parentOf(cur)) {
		x.chosen.Set(path)
	}
	x.open.Set(path, open)
	x.sync()
}

// fileManager is what the platform calls the app that shows folders.
func fileManager(goos string) string {
	switch goos {
	case "windows":
		return "File Explorer"
	case "darwin":
		return "Finder"
	}
	return "File Manager"
}

// revealPath shows path in the file manager; tests replace it.
var revealPath = func(path string) {
	if isVolumeRoot(path) {
		go mygo.Shell.OpenPath(path) // it has no folder to show it in
		return
	}
	mygo.Shell.ShowItemInFolder(path)
}
