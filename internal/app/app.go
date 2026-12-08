// NotepadGo is a plain-text editor in MyGo native UI with tabs, as
// Notepad++ has them: one window holds every open document, each in a tab
// with its own editor, undo history, find panel and Markdown preview
// (tabs.go). The tabs, with whatever they hold unsaved, untitled ones
// included, are kept as a session, backed up as they change (session.go),
// so that quitting asks nothing and the next launch brings them back, as
// Notepad++'s session snapshot does. It has syntax highlighting
// (ui/editor), a Markdown preview beside the text (View > Markdown
// Preview, Ctrl+Shift+V), a File menu with New Tab, Open, Open Recent,
// Save, Save As, Save All, Revert, Encoding, Reopen with Encoding, Line
// Endings, Close Tab, Close All Tabs and Exit, native file dialogs, the
// file name and a "*" for unsaved changes in the title, a Save / Don't
// Save / Cancel prompt before a tab with unsaved changes closes, View >
// Theme (System, Light, Dark), and Help > About and Check for Updates (the
// app also checks in the background, and asks before it installs an
// update). A single instance runs: files opened while it does open in
// its tabs.
package app

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

// ---- Theme ----

// themeFile is where the chosen appearance is kept, in PathUserData.
func themeFile() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "theme.txt")
}

func loadTheme() mygo.ThemeSource {
	if f := themeFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			switch s := mygo.ThemeSource(strings.TrimSpace(string(b))); s {
			case mygo.ThemeLight, mygo.ThemeDark, mygo.ThemeSystem:
				return s
			}
		}
	}
	return mygo.ThemeSystem
}

func saveTheme(s mygo.ThemeSource) {
	if f := themeFile(); f != "" {
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			log.Println("saving theme:", err)
		}
	}
}

var menu *mygo.Menu

// setTheme applies an appearance to every window, checks its menu item and
// remembers it for the next launch.
func setTheme(s mygo.ThemeSource) {
	mygo.Theme.SetSource(s)
	check("theme-"+string(s), true)
	saveTheme(s)
}

func themeItem(label string, s mygo.ThemeSource, current mygo.ThemeSource) *mygo.MenuItem {
	return &mygo.MenuItem{
		ID: "theme-" + string(s), Label: label, Type: mygo.MenuItemRadio, Checked: s == current,
		Click: func(*mygo.MenuItem, *mygo.Window) { setTheme(s) },
	}
}

// ---- Encoding menu ----

// noteOf returns the note of the tab win shows, which menu items act on.
func noteOf(win *mygo.Window) *note { return workspaceOf(win).active() }

// syncMenus checks the encoding and line ending of n in File > Encoding and
// File > Line Endings, and whether its preview shows and its lines wrap.
func syncMenus(n *note) {
	if menu == nil || n == nil {
		return
	}
	check("enc-"+n.encoding, true)
	check("eol-"+n.lineEnding, true)
	check("md-preview", n.preview)
	check("word-wrap", n.ws.wraps(n))
}

// check checks or unchecks the menu item id, only when it is not so
// already. Every change of an item redraws the menu bar of every window,
// and on Windows the title bar with it, once per item of its radio group:
// setting them all anew at each change of tab or window made the title
// bars flash.
func check(id string, v bool) {
	if menu == nil {
		return
	}
	if it := menu.ItemByID(id); it != nil && it.IsChecked() != v {
		it.SetChecked(v)
	}
}

func lineEndingItems() (items []*mygo.MenuItem) {
	for _, e := range textfile.LineEndings {
		id := e.ID
		items = append(items, &mygo.MenuItem{
			ID: "eol-" + id, Label: e.Label, Type: mygo.MenuItemRadio, Checked: id == textfile.DefaultLineEnding(),
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if n := noteOf(win); n != nil {
					n.setLineEnding(id)
				}
			},
		})
	}
	return items
}

func encodingItems() (set, reopen []*mygo.MenuItem) {
	for _, e := range textfile.Encodings {
		id := e.ID
		set = append(set, &mygo.MenuItem{
			ID: "enc-" + id, Label: e.Label, Type: mygo.MenuItemRadio, Checked: id == textfile.DefaultEncoding,
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if n := noteOf(win); n != nil {
					n.setEncoding(id)
				}
			},
		})
		reopen = append(reopen, &mygo.MenuItem{
			Label: e.Label,
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if n := noteOf(win); n != nil {
					n.reopenWithEncoding(id)
				}
			},
		})
	}
	return set, reopen
}

// pending are the files the system asked to open before the window was
// made.
var pending struct {
	sync.Mutex
	paths []string
}

// openFile opens a file the system asked to open: from Finder, the Dock or
// Open Recent.
func openFile(path string) {
	w := workspaceOf(nil)
	if w == nil || w.win == nil {
		pending.Lock()
		pending.paths = append(pending.paths, path)
		pending.Unlock()
		return
	}
	w.open([]string{path})
}

// start makes the windows of the session, the first with the files the
// app was started with, or else an untitled document.
func start() {
	g := newGroup(openSession())
	g.show = showWindow
	notepad = g
	w := g.newWorkspace()
	w.restore()
	wd, _ := os.Getwd()
	pending.Lock()
	paths := append(fileArgs(os.Args[1:], wd), pending.paths...)
	pending.paths = nil
	pending.Unlock()
	w.openNow(paths)
	if len(w.notes) == 0 {
		w.newTab()
	}
	for _, o := range slices.Clone(g.windows) {
		showWindow(o, nil, 0, 0)
	}
	g.focused = w
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		t := g.target()
		if t == nil {
			return
		}
		if paths := fileArgs(args, wd); len(paths) > 0 {
			t.open(paths)
		}
		t.win.Show()
		t.win.Focus()
	})
	// Quitting keeps the tabs of every window for the next launch, as
	// Notepad++ does.
	mygo.App.OnBeforeQuit(g.beforeQuit)
	syncMenus(w.active())
}

// showWindow makes the window of w: at pos and width by height when
// given, else where the session had it, else, for the first window, where
// it was last.
func showWindow(w *workspace, pos *mygo.Point, width, height int) {
	opts := mygo.WindowOptions{Title: Name, Width: 900, Height: 640, Content: ui.View(w.view)}
	switch {
	case pos != nil:
		opts.Position = pos
	case w.bounds != nil:
		b := *w.bounds
		opts.Position = &mygo.Point{X: b.X, Y: b.Y}
		width, height = b.Width, b.Height
	default:
		opts.StateKey = "note"
	}
	if width > 0 && height > 0 {
		opts.Width, opts.Height = width, height
	}
	w.win = mygo.NewWindow(opts)
	w.win.OnFocus(func() {
		w.group().focused = w
		w.checkDisk()
		syncMenus(w.active())
	})
	// Closing the last window, as quitting does, keeps the tabs for the
	// next launch; closing one of several closes its tabs.
	w.win.OnClose(w.closing)
}

func Run() {
	// Files opened while NotepadGo runs open in its tabs.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	// Checks for updates in the background a few seconds after launch and
	// then daily, without blocking the UI; builds that cannot update
	// themselves (development builds, package installs) never check.
	mygo.Use(updater.Plugin)
	current := loadTheme()
	mygo.Theme.SetSource(current)
	setEnc, reopenEnc := encodingItems()
	// command is a menu item acting on the workspace.
	command := func(label, accel string, fn func(w *workspace)) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accel, Click: func(_ *mygo.MenuItem, win *mygo.Window) {
			if w := workspaceOf(win); w != nil {
				fn(w)
			}
		}}
	}
	menu = mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "File", Submenu: []*mygo.MenuItem{
			command("New Tab", "CmdOrCtrl+N", (*workspace).newTab),
			command("New Window", "CmdOrCtrl+Shift+N", (*workspace).newWindow),
			command("Open…", "CmdOrCtrl+O", (*workspace).openDialog),
			{Role: mygo.RoleOpenRecent},
			mygo.Separator(),
			command("Save", "CmdOrCtrl+S", func(w *workspace) { w.save(w.active(), saveNormal, nil) }),
			command("Save As…", "CmdOrCtrl+Shift+S", func(w *workspace) { w.save(w.active(), saveAs, nil) }),
			command("Save All", "CmdOrCtrl+Alt+S", (*workspace).saveAll),
			command("Revert", "", func(w *workspace) { w.revert(w.active()) }),
			mygo.Separator(),
			{Label: "Encoding", Submenu: setEnc},
			{Label: "Reopen with Encoding", Submenu: reopenEnc},
			{Label: "Line Endings", Submenu: lineEndingItems()},
			mygo.Separator(),
			command("Close Tab", "CmdOrCtrl+W", func(w *workspace) { w.closeTab(w.active(), nil) }),
			command("Close All Tabs", "CmdOrCtrl+Shift+W", func(w *workspace) { w.closeTabs(slices.Clone(w.notes)) }),
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		findMenu(),
		selectionMenu(),
		{Label: "View", Submenu: []*mygo.MenuItem{
			{Label: "Theme", Submenu: []*mygo.MenuItem{
				themeItem("System", mygo.ThemeSystem, current),
				themeItem("Light", mygo.ThemeLight, current),
				themeItem("Dark", mygo.ThemeDark, current),
			}},
			{ID: "md-preview", Label: "Markdown Preview", Type: mygo.MenuItemCheckbox, Accelerator: "CmdOrCtrl+Shift+V",
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if n := noteOf(win); n != nil {
						n.togglePreview()
					}
				}},
			{ID: "word-wrap", Label: "Word Wrap", Type: mygo.MenuItemCheckbox, Accelerator: "Alt+Z",
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if w := workspaceOf(win); w != nil {
						w.toggleWrap()
					}
				}},
			mygo.Separator(),
			{Label: "Toggle Light/Dark", Accelerator: "CmdOrCtrl+Shift+D", Click: func(*mygo.MenuItem, *mygo.Window) {
				if mygo.Theme.IsDark() {
					setTheme(mygo.ThemeLight)
				} else {
					setTheme(mygo.ThemeDark)
				}
			}},
			mygo.Separator(),
			command("Zoom In", "CmdOrCtrl+=", (*workspace).zoomIn),
			command("Zoom Out", "CmdOrCtrl+-", (*workspace).zoomOut),
			command("Restore Default Zoom", "CmdOrCtrl+0", func(w *workspace) {
				if !w.active().chord(ui.Cmd, ui.Key0) { // Ctrl+K, Ctrl+0 folds everything
					w.resetZoom()
				}
			}),
			mygo.Separator(),
			command("Next Tab", "CmdOrCtrl+PageDown", func(w *workspace) { w.cycle(1) }),
			command("Previous Tab", "CmdOrCtrl+PageUp", func(w *workspace) { w.cycle(-1) }),
		}},
		{Role: mygo.RoleWindowMenu},
		helpMenu(),
	})
	mygo.App.SetMenu(menu)
	mygo.App.OnOpenFile(openFile)
	mygo.App.WhenReady(start)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
