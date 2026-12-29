// NotepadGo is a plain-text editor in MyGo native UI with tabs, as
// Notepad++ has them: one window holds every open document, each in a tab
// with its own editor, undo history, find panel and Markdown live preview
// (tabs.go). The tabs, with whatever they hold unsaved, untitled ones
// included, are kept as a session, backed up as they change (session.go),
// so that quitting asks nothing and the next launch brings them back, as
// Notepad++'s session snapshot does. It has syntax highlighting
// (ui/editor), a Markdown live preview in the editor, as Obsidian's, with
// Mermaid diagrams and LaTeX math (View > Markdown Preview, Ctrl+Shift+V; livepreview.go),
// a File menu with New Tab, Open, Open Folder (explorer.go), Open Recent,
// Save, Save As, Save All, Revert, Encoding, Reopen with Encoding, Line
// Endings, Close Tab, Close All Tabs and Exit, native file dialogs, the
// file name and a "*" for unsaved changes in the title, a Save / Don't
// Save / Cancel prompt before a tab with unsaved changes closes, View >
// Theme (System, Light and Dark, and the app's own: Paper, Mint, Gray,
// Midnight and Coffee; theme.go), View > Paper Mode (paper.go), File >
// New Note Mode, the mode new tabs and sticky notes open in, View > Outline, the headings of a
// Markdown document at the right, to jump to (outline.go), View > Sticky Note and Always on Top
// (sticky.go), and Help > About and Check for Updates (the
// app also checks in the background, and asks before it installs an
// update). A single instance runs: files opened while it does open in
// its tabs.
package app

import (
	"log"
	"os"
	"runtime"
	"slices"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

var menu *mygo.Menu

// ---- Encoding menu ----

// noteOf returns the note of the tab win shows, which menu items act on.
func noteOf(win *mygo.Window) *note { return workspaceOf(win).active() }

// syncMenus checks the encoding and line ending of n in File > Encoding and
// File > Line Endings, and whether its preview shows and its lines wrap.
func syncMenus(n *note) {
	if menu == nil || n == nil {
		return
	}
	// Some save formats are palette-only, so a previous menu choice may
	// need to be cleared without checking a new radio item.
	if menu.ItemByID("enc-"+n.encoding) == nil {
		for _, enc := range textfile.Encodings {
			check("enc-"+enc.ID, false)
		}
	} else {
		check("enc-"+n.encoding, true)
	}
	check("eol-"+n.lineEnding, true)
	check("md-preview", n.preview)
	check("word-wrap", n.ws.wraps(n))
	check("outline", n.ws.group().outlineOn())
	check("line-stripes", n.ws.group().lineStripes)
	check("paper", n.paper)
	check(newModeItem(n.ws.group().newMode), true)
	check("sticky", n.ws.sticky)
	check("on-top", n.ws.pinned)
	n.ws.checkFolderMenus()
	n.ws.checkSpaceMenus()
}

// enable enables or disables the menu item id, only when it is not so
// already, as check does.
func enable(id string, v bool) {
	if menu == nil {
		return
	}
	if it := menu.ItemByID(id); it != nil && it.IsEnabled() != v {
		it.SetEnabled(v)
	}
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

// newModeItems are the items of File > New Note Mode.
func newModeItems() (items []*mygo.MenuItem) {
	for _, m := range newModes {
		mode := m.id
		items = append(items, &mygo.MenuItem{
			ID: newModeItem(mode), Label: m.label, Type: mygo.MenuItemRadio, Checked: mode == modePlain,
			Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if w := workspaceOf(win); w != nil {
					w.group().setNewMode(mode)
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
		reopen = append(reopen, &mygo.MenuItem{ID: "reopen-" + id,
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
// Open Recent, in a window with tabs (openFiles).
func openFile(path string) {
	w := workspaceOf(nil)
	if w == nil || w.win == nil {
		pending.Lock()
		pending.paths = append(pending.paths, path)
		pending.Unlock()
		return
	}
	w.group().restoreReminderWindows()
	w.group().openFiles([]string{path})
}

// start makes the windows of the session, and opens the files the app
// was started with in its first window with tabs, or a new one when the
// session has only sticky notes; a window left with nothing shows an
// untitled document.
func start() {
	g := newGroup(openSession())
	g.show = showWindow
	g.quit = mygo.App.Quit
	notepad = g
	g.followDisplays()
	w := g.newWorkspace()
	w.restore()
	if next := w.beside(); next != nil && len(w.notes) == 0 {
		// The files it had are gone, and its window has other workspaces.
		w.dispose()
		w = next
	}
	w = g.front(w.frame)
	g.loadPreferences()
	wd, _ := os.Getwd()
	pending.Lock()
	paths := append(fileArgs(os.Args[1:], wd), pending.paths...)
	pending.paths = nil
	pending.Unlock()
	t := w
	if len(paths) > 0 {
		if t = g.desk(); t == nil {
			t = g.newWorkspace() // made with the others below
		}
	}
	g.focus(t)
	t.openNow(paths)
	if len(t.notes) == 0 {
		t.newTab()
	}
	if t != w && len(w.notes) == 0 {
		g.windows = slices.DeleteFunc(g.windows, func(o *workspace) bool { return o == w })
	}
	// A file open already may have brought the workspace that has it.
	t = g.target()
	for _, f := range g.frames() {
		showWindow(g.front(f), nil, 0, 0)
	}
	g.focus(t)
	if message, detail := g.recovered.message(); message != "" {
		tellUser(t, message, detail)
	}
	g.startReminders()
	g.watchFiles()
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		if testBuild && slices.Contains(args, quitFlag) {
			mygo.App.Quit()
			return
		}
		g.restoreReminderWindows()
		t := g.target()
		if paths := fileArgs(args, wd); len(paths) > 0 {
			t = g.openFiles(paths)
		}
		if t == nil || t.win == nil {
			return
		}
		t.show()
	})
	// Quitting keeps the tabs of every window for the next launch, as
	// Notepad++ does.
	mygo.App.OnBeforeQuit(g.beforeQuit)
	syncMenus(w.active())
}

// showWindow makes the window of w and the workspaces it shares it with: at pos and width by height when
// given, else where it was on the displays there are now, or last; the
// first window with tabs, and a new one, where the system keeps it.
func showWindow(w *workspace, pos *mygo.Point, width, height int) {
	opts := mygo.WindowOptions{Title: titleName(), Width: deskWidth, Height: deskHeight, Content: ui.View(w.view)}
	g := w.group()
	f := w.frame
	index := slices.Index(g.frames(), f)
	p, known := w.placeOn(g.displays)
	if len(w.places) > 0 {
		p.Bounds = reachable(p.Bounds, w.sticky, index, mygo.Screen.Displays())
	}
	putBack := false
	switch {
	case pos != nil:
		opts.Position = pos
	case len(w.places) > 0 && (w.sticky || index > 0):
		opts.Position = &mygo.Point{X: p.Bounds.X, Y: p.Bounds.Y}
		width, height = p.Bounds.Width, p.Bounds.Height
		opts.Maximized = p.Maximized
	default:
		opts.StateKey = "note"
		// The system keeps one place, whatever the displays: the window
		// shows once moved to its place on these.
		putBack = known
		opts.Hidden = known
	}
	if width > 0 && height > 0 {
		opts.Width, opts.Height = width, height
	}
	// A sticky note has no title bar, its view drawing the bar that moves
	// it, and its menu bar shows only while Alt or F10 opens it.
	if w.sticky {
		opts.StateKey = ""
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.HideWindowButtons = true
		opts.AutoHideMenuBar = true
		opts.MinWidth, opts.MinHeight = 180, 120
	}
	opts.AlwaysOnTop = w.pinned
	win := mygo.NewWindow(opts)
	w.win = win
	w.returning = false
	if putBack {
		w.putBack(p)
		win.Show()
	}
	// shown is the workspace the window shows now, nil once it closes. A
	// window that becomes a sticky note, or a window again, is made anew
	// (setSticky): the old one, closing, has nothing to do.
	shown := func() *workspace {
		if f.win != win {
			return nil
		}
		return g.front(f)
	}
	// Kept as it changes, for when the window is minimized, or its display
	// goes away.
	keep := func() {
		if w := shown(); w != nil {
			w.keepPlace()
		}
	}
	keep()
	win.OnMove(keep)
	win.OnResize(keep)
	restored := func() {
		if w := shown(); w != nil {
			w.restored()
		}
	}
	win.OnRestore(restored)
	win.OnLeaveFullScreen(restored)
	win.OnBlur(func() {
		if w := shown(); w != nil {
			w.chordState = pendingKeys{}
		}
	})
	win.OnFocus(func() {
		w := shown()
		if w == nil {
			return
		}
		g.focus(w)
		w.checkDisk()
		syncMenus(w.active())
	})
	// Closing the last window, as quitting does, keeps the tabs for the
	// next launch; closing one of several closes its tabs.
	win.OnClose(func(e *mygo.CloseEvent) {
		if w := shown(); w != nil {
			w.closing(e)
		}
	})
}

func Run() {
	registerPaperFonts()
	// A test build has settings, a session and a single instance of its
	// own, or NotepadGo's when chosen (profile.go): PathUserData and the
	// lock follow the app's name.
	if testBuild {
		stableProfile = markedStableProfile()
		mygo.App.SetName(profileName())
	}
	// Files opened while NotepadGo runs open in its tabs.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	// A test build started with --quit only asks the running one to quit
	// (scripts/build-test.ps1, before it builds): with none running, it
	// has nothing to do.
	if testBuild && slices.Contains(os.Args[1:], quitFlag) {
		return
	}
	// Checks for updates in the background a few seconds after launch and
	// then daily, without blocking the UI; builds that cannot update
	// themselves (development builds, package installs) never check, nor
	// does a test build.
	if !testBuild {
		mygo.Use(updater.Plugin)
	}
	current := loadTheme()
	applyTheme(current)
	menu = mygo.NewMenu(append(appMenuItems(current), helpMenu()))
	mygo.App.SetMenu(menu)
	mygo.App.OnOpenFile(openFile)
	mygo.App.WhenReady(start)
	// Register before Run so a click that launches the app can select its
	// restored tab once start has built the windows.
	mygo.App.OnNotificationClick(func(id string) {
		mygo.App.WhenReady(func() { notepad.openReminder(id) })
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func appMenuItems(current string) []*mygo.MenuItem {
	setEnc, reopenEnc := encodingItems()
	onWorkspace := func(fn func(w *workspace)) func(*mygo.MenuItem, *mygo.Window) {
		return func(_ *mygo.MenuItem, win *mygo.Window) {
			if w := workspaceOf(win); w != nil {
				fn(w)
			}
		}
	}
	// command is a menu item acting on the workspace.
	command := func(label, accel string, fn func(w *workspace)) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accel, Click: onWorkspace(fn)}
	}
	items := []*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "File", Submenu: []*mygo.MenuItem{
			command("New Tab", "CmdOrCtrl+N", (*workspace).newTab),
			command("New Window", "CmdOrCtrl+Shift+N", (*workspace).newWindow),
			command("New Workspace", "", (*workspace).newWorkspace),
			{Label: "New Note Mode", Submenu: newModeItems()},
			command("Open…", "CmdOrCtrl+O", (*workspace).openDialog),
			{ID: "open-folder", Label: "Open Folder…", Click: onWorkspace((*workspace).openFolderDialog)},
			{ID: "close-folder", Label: "Close Folder", Click: onWorkspace((*workspace).closeFolder)},
			{Role: mygo.RoleOpenRecent},
			command(reopenClosedLabel, "CmdOrCtrl+Shift+T", (*workspace).reopenClosed),
			mygo.Separator(),
			command("Preferences…", "CmdOrCtrl+,", func(w *workspace) { w.openPreferences(false) }),
			command("Keyboard Shortcuts…", "", func(w *workspace) { w.openPreferences(true) }),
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
			{ID: "close-workspace", Label: "Close Workspace", Click: onWorkspace((*workspace).closeSpace)},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		findMenu(),
		{Label: "View", Submenu: []*mygo.MenuItem{
			{Label: "Theme", Submenu: themeMenu(current)},
			{ID: "explorer", Label: "Explorer", Type: mygo.MenuItemCheckbox, Accelerator: "CmdOrCtrl+B",
				Click: onWorkspace((*workspace).toggleExplorer)},
			{ID: "md-preview", Label: "Markdown Preview", Type: mygo.MenuItemCheckbox, Accelerator: "CmdOrCtrl+Shift+V",
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if n := noteOf(win); n != nil {
						n.togglePreview()
					}
				}},
			{ID: "paper", Label: "Paper Mode", Type: mygo.MenuItemCheckbox, Accelerator: "CmdOrCtrl+Alt+P",
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if w := workspaceOf(win); w != nil {
						w.togglePaper()
					}
				}},
			{ID: "word-wrap", Label: "Word Wrap", Type: mygo.MenuItemCheckbox, Accelerator: "Alt+Z",
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if w := workspaceOf(win); w != nil {
						w.toggleWrap()
					}
				}},
			{ID: "outline", Label: "Outline", Type: mygo.MenuItemCheckbox, Accelerator: "CmdOrCtrl+Shift+O", Checked: true,
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if w := workspaceOf(win); w != nil {
						w.toggleOutline()
					}
				}},
			{ID: "line-stripes", Label: "Alternate Line Colors", Type: mygo.MenuItemCheckbox,
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if w := workspaceOf(win); w != nil {
						w.toggleLineStripes()
					}
				}},
			mygo.Separator(),
			{ID: "sticky", Label: "Sticky Note", Type: mygo.MenuItemCheckbox, Accelerator: "CmdOrCtrl+Alt+N",
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if w := workspaceOf(win); w != nil {
						w.toggleSticky()
					}
				}},
			{ID: "on-top", Label: "Always on Top", Type: mygo.MenuItemCheckbox, Accelerator: "CmdOrCtrl+Alt+T",
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					if w := workspaceOf(win); w != nil {
						w.setPinned(!w.pinned)
					}
				}},
			mygo.Separator(),
			{ID: "background", Label: "Background…", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if n := noteOf(win); n != nil {
					n.showSettings()
				}
			}},
			{Label: "Toggle Light/Dark", Accelerator: "CmdOrCtrl+Shift+D", Click: func(*mygo.MenuItem, *mygo.Window) {
				if mygo.Theme.IsDark() {
					setTheme("light")
				} else {
					setTheme("dark")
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
			{ID: "next-workspace", Label: "Next Workspace", Accelerator: "CmdOrCtrl+Alt+PageDown",
				Click: onWorkspace(func(w *workspace) { w.cycleSpace(1) })},
			{ID: "previous-workspace", Label: "Previous Workspace", Accelerator: "CmdOrCtrl+Alt+PageUp",
				Click: onWorkspace(func(w *workspace) { w.cycleSpace(-1) })},
			{ID: "merge-windows", Label: "Merge All Windows", Click: onWorkspace((*workspace).mergeWindows)},
		}},
	}
	if runtime.GOOS == "darwin" {
		items = append(items, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
	}
	return items
}
