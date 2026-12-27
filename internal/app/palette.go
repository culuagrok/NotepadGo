package app

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/editor"
)

// Each palette belongs to the view, so replacing a sticky window also
// releases its shortcuts and any pending search.
func (w *workspace) palettes() {
	files := w.filePalette()
	fonts := w.fontPalette("Change Font")
	commands := command.NewState()
	commands.Label = "Command Palette"
	commands.Placeholder = "Search commands…"
	commands.Width = 640
	var list actions
	ui.Watch(commands.Open.Get, func(open, _ bool) {
		if !open {
			list = actions{} // Release closures holding the previous tab.
		}
	})
	openFiles := func() { files.Open.Set(true) }
	openFonts := func() { fonts.Open.Set(true) }
	openCommands := func() {
		list = w.commands(openFiles, openFonts)
		commands.Open.Set(true)
	}
	w.runAction = func(id string) bool {
		switch id {
		case "window.commandPalette":
			openCommands()
		case "window.quickOpen":
			openFiles()
		case "view.changeFont":
			openFonts()
		default:
			if cmd, ok := editor.CommandNamed(strings.TrimPrefix(id, "editor.")); ok && strings.HasPrefix(id, "editor.") {
				if n := w.active(); n != nil {
					n.code.Run(cmd)
					return true
				}
				return false
			}
			a := w.commands(openFiles, openFonts)
			if i := a.index(id); i >= 0 {
				a.run[i]()
				return true
			}
			return false
		}
		return true
	}
	command.Palette(commands, func() []command.Item {
		if commands.Query.Get() == "" {
			return list.idle
		}
		return list.items
	}, func(id string) {
		if i := list.index(id); i >= 0 {
			g := w.group()
			for j, old := range g.recentCommands {
				if old == list.items[i].Title {
					g.recentCommands[j] = id
				}
			}
			g.recentCommands.remember(id)
			g.touch()
			list.run[i]()
		}
	})
}

type actions struct {
	items []command.Item
	idle  []command.Item // empty query, with recent commands first
	run   []func()
}

func (a actions) index(id string) int {
	return slices.IndexFunc(a.items, func(c command.Item) bool { return c.ID == id })
}

// Existing sessions can contain titles. New entries use stable command IDs.
type recentCommands [3]string

func (r *recentCommands) remember(title string) {
	i := slices.Index(r[:], title)
	if i < 0 {
		i = len(r) - 1
	}
	copy(r[1:], r[:i])
	r[0] = title
}

func (r recentCommands) first(items []command.Item) []command.Item {
	if r == (recentCommands{}) {
		return items
	}
	// Move existing rows so that Enter and clicks still use their original
	// IDs. Skip actions unavailable here, e.g. colors outside a sticky note.
	rows := slices.Clone(items)
	next := 0
	for _, title := range r {
		if title == "" {
			continue
		}
		for i := next; i < len(rows); i++ {
			if rows[i].ID == title || rows[i].Title == title {
				item := rows[i]
				item.Detail = "Recent · " + item.Detail
				copy(rows[next+1:i+1], rows[next:i])
				rows[next] = item
				next++
				break
			}
		}
	}
	return rows
}

func (a *actions) add(id, title, detail, keywords string, key ui.KeyShortcut, run func()) {

	a.items = append(a.items, command.Item{
		ID: id, Title: title, Detail: detail, Keywords: keywords, Shortcut: key,
	})
	a.run = append(a.run, run)
}

func (w *workspace) commands(openFiles, openFonts func()) actions {
	a := w.collectCommands(openFiles, openFonts, ui.Current(), false)
	if p := w.group().prefs; p != nil {
		for i, it := range a.items {
			id := it.ID
			a.items[i].Shortcut = w.firstKey(id)
			if keys := p.keys.active[id]; len(keys) > 0 && (!keys[0].second.IsZero() || keys[0].first.String() == "") {
				a.items[i].Detail += " · " + keys[0].String()
			}
		}
	}
	a.idle = w.group().recentCommands.first(a.items)
	return a
}

func (w *workspace) collectCommands(openFiles, openFonts func(), ctx *ui.Context, all bool) actions {
	var a actions
	a.add("window.quickOpen", "Quick Open…", "Search files and tabs by name", "file switch goto open recent", ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyP}, openFiles)
	a.add("view.paper", "Paper Mode", "Toggle notebook paper for this tab", "notebook handwriting giấy vở ô ly", ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyP}, w.togglePaper)
	a.add("view.paperSettings", "Paper Settings…", "Choose ruling, ink and handwriting", "paper mode notebook grid handwriting dòng kẻ ô ly màu mực", ui.KeyShortcut{}, func() {
		if n := w.active(); n != nil {
			n.setPaper(true, true)
		}
	})
	// A sticky note shows no folder.
	if all || !w.sticky {
		a.add("file.openFolder", "Open Folder…", "File · Browse and search a folder in Explorer", "directory project workspace browse tree", ui.KeyShortcut{}, w.openFolderDialog)
		if all || w.explorer().root != "" {
			a.add("file.closeFolder", "Close Folder", "File · Close the folder of this window, keeping its tabs", "directory project workspace", ui.KeyShortcut{}, w.closeFolder)
		}
		a.add("view.explorer", "Explorer", "View · Show or hide the files of the open folder", "sidebar folder files tree browse toggle", ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyB}, w.toggleExplorer)
	}
	scope := "normal windows"
	if w.sticky {
		scope = "sticky notes"
	}
	mode := "Editor"
	if n := w.active(); n != nil && n.paper {
		mode = "Paper Mode"
	}
	a.add("view.changeFont", "Change Font…", mode+" font for "+scope, "font family typeface", ui.KeyShortcut{}, openFonts)
	a.add("view.resetFont", "Reset Font", "Restore "+mode+" font for "+scope, "font family", ui.KeyShortcut{}, func() { w.setFont("") })
	a.add("preferences.settingsJSON", "Edit Settings JSON", "Preferences", "user defaults config", ui.KeyShortcut{}, func() {
		if p := w.group().prefs; p != nil {
			p.openJSON(0)
		}
	})
	a.add("preferences.keysJSON", "Edit Keyboard Shortcuts JSON", "Preferences", "keybindings hotkeys user defaults", ui.KeyShortcut{}, func() {
		if p := w.group().prefs; p != nil {
			p.openJSON(1)
		}
	})
	if all {
		w.menuCommands(&a, appMenuItems("system"), "")
	} else if menu != nil {
		w.menuCommands(&a, menu.Items(), "")
	}
	if n := w.active(); n != nil {
		if f := n.find.bar.Peek(); f != nil {
			find := func(id, title string, run func()) {
				a.add(id, title, "Find and Replace", "search", ui.KeyShortcut{}, func() {
					if n.find.bar.Peek() == f && w.active() == n {
						run()
					}
				})
			}
			find("findPanel.close", "Close Find Panel", f.Close)
			find("findPanel.regex", "Toggle Regular Expression", func() { f.Regexp().Set(!f.Regexp().Peek()) })
			find("findPanel.case", "Toggle Match Case", func() { f.CaseSensitive().Set(!f.CaseSensitive().Peek()) })
			find("findPanel.word", "Toggle Whole Word", func() { f.WholeWord().Set(!f.WholeWord().Peek()) })
			find("findPanel.all", "Select All Find Results", func() { findAll(f) })
			if f.Replacing().Peek() {
				find("replacement.replaceAll", "Replace All", f.ReplaceAll)
			}
		}
		for _, act := range w.tabActions(n, ctx) {
			if (!all && act.disabled) || act.name == "" || act.name == "Close" || act.name == "Close All" || act.name == reopenClosedLabel {
				continue
			}
			a.add(tabIDs[act.name], act.name, "Tab", "file tab", ui.KeyShortcut{}, func() {
				if w.active() == n {
					act.run()
				}
			})
		}
	}
	if all || w.sticky {
		for _, color := range noteColors {
			a.add("color."+color.id, "Note Color · "+color.label, "Sticky Note", "sticky", ui.KeyShortcut{}, func() { w.setColor(color.id) })
		}
	}
	for _, t := range transformations {
		aliases := strings.ReplaceAll(t.name, "→", "->") + " " + t.aliases
		a.add("text."+t.id, t.name, "Text · Selection or entire document", "convert text "+aliases, ui.KeyShortcut{}, func() {
			if n := w.active(); n != nil {
				if n.code.TabSize > 0 && (t.id == "tabsToSpaces" || t.id == "spacesToTabs") {
					n.transform(func(text string) string { return tabStopsAt(text, t.id == "spacesToTabs", n.code.TabSize) })
				} else {
					n.transform(t.apply)
				}
			}
		})
	}
	for _, c := range conversions {
		detail := "Encoding · Convert text and set the save encoding"
		if c.decode != nil {
			detail = "Decode · Save to another file"
		}
		aliases := strings.ReplaceAll(c.name, "→", "->") + " " + c.source + " " + c.target
		a.add(c.commandID(), c.name, detail, "convert code encoding "+aliases, c.key, func() { w.convert(c) })
	}
	w.editorCommands(&a)
	w.editCommands(&a, ctx)
	if all || w.active().canInsertMarkdownBlock() {
		a.add("edit.insertPeakHours", "Insert Peak Hours", "Markdown · Show the current rate and next change",
			"markdown off-peak pricing discount schedule time zone UTC GMT local", ui.KeyShortcut{}, func() {
				w.active().insertMarkdownBlock(peakHoursSample)
			})
		a.add("edit.insertAccountTracker", "Insert Account Tracker", "Markdown · Track accounts that expire without a sign-in",
			"markdown table accounts login inactive expire expiry cloud storage tracker template", ui.KeyShortcut{}, func() {
				if n := w.active(); n.canInsertMarkdownBlock() {
					now := time.Now()
					if ctx != nil {
						now = ctx.Now().Local()
					}
					n.insertMarkdownBlock(accountTrackerSample(now))
				}
			})
		a.add("edit.insertTaskTracker", "Insert Task Tracker", "Markdown · Track to-dos with due dates and repeats",
			"markdown table tasks todo to-do checklist deadline due repeat recurring reminder tracker template", ui.KeyShortcut{}, func() {
				if n := w.active(); n.canInsertMarkdownBlock() {
					now := time.Now()
					if ctx != nil {
						now = ctx.Now().Local()
					}
					n.insertMarkdownBlock(taskTrackerSample(now))
				}
			})
		a.add("edit.insertKanbanBoard", "Insert Kanban Board", "Markdown · Move cards between lanes such as To do, Doing and Done",
			"markdown table kanban board cards lanes columns todo doing done status workflow project tracker template", ui.KeyShortcut{}, func() {
				if n := w.active(); n.canInsertMarkdownBlock() {
					now := time.Now()
					if ctx != nil {
						now = ctx.Now().Local()
					}
					n.insertMarkdownBlock(kanbanBoardSample(now))
				}
			})
		a.add("edit.insertSubscriptionTracker", "Insert Subscription Tracker", "Markdown · Insert a sample subscription table",
			"markdown table subscriptions billing recurring tracker template", ui.KeyShortcut{}, func() {
				if n := w.active(); n.canInsertMarkdownBlock() {
					now := time.Now()
					if ctx != nil {
						now = ctx.Now().Local()
					}
					n.insertSubscriptionTracker(now)
				}
			})
	}
	a.add("window.subscriptionInsights", "Subscription Insights", "Subscriptions · Costs and forecasts across all open trackers",
		"spending analytics billing forecast renewals monthly yearly", ui.KeyShortcut{}, w.openSubscriptionInsights)
	a.add(hideToTrayCommandID, hideToTrayCommandTitle,
		"Subscriptions · Keep reminders running in the system tray",
		"subscriptions reminders tray background hide minimize", ui.KeyShortcut{}, func() {
			w.hideToTrayForReminders(ctx)
		})
	if !testBuild {
		a.add(enableOpenAtLoginCommandID, enableOpenAtLoginCommandTitle,
			"Startup · Start "+appName+" when you sign in",
			"startup autostart login boot subscriptions reminders", ui.KeyShortcut{}, func() {
				w.setOpenAtLogin(true, ctx)
			})
		a.add(disableOpenAtLoginCommandID, disableOpenAtLoginCommandTitle,
			"Startup · Do not start "+appName+" when you sign in",
			"startup autostart login boot subscriptions reminders", ui.KeyShortcut{}, func() {
				w.setOpenAtLogin(false, ctx)
			})
	}
	if all || w.win != nil {
		a.add("window.minimize", "Minimize Window", "Window", "", ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyM}, w.win.Minimize)
		a.add("window.close", "Close Window", "Window", "", ui.KeyShortcut{}, w.win.Close)
		a.add("window.fullScreen", "Toggle Full Screen", "Window", "", ui.KeyShortcut{}, w.win.ToggleFullScreen)
		a.add("file.quit", "Quit "+appName, "File", "exit", ui.KeyShortcut{}, mygo.App.Quit)
	}

	return a
}

// Reuse the app's actual actions and shortcuts, including submenus. The
// native Edit roles have editor equivalents. Quick Open includes recents.
func (w *workspace) menuCommands(a *actions, items []*mygo.MenuItem, path string) {
	for _, it := range items {
		if it.Role != "" || !it.IsVisible() || !it.IsEnabled() {
			continue
		}
		if len(it.Submenu) > 0 {
			w.menuCommands(a, it.Submenu, strings.TrimSpace(path+" "+it.Label))
			continue
		}
		if it.Click == nil || menuCommandID(it, path) == "" {
			continue
		}
		key, _ := ui.ParseKeyShortcut(it.Accelerator)
		title := it.Label
		if _, sub, ok := strings.Cut(path, " "); ok {
			title = sub + " · " + title
		}
		// A command the palette has already, as Paper Mode, shows once.
		if slices.ContainsFunc(a.items, func(c command.Item) bool { return c.Title == title }) {
			continue
		}
		a.add(menuCommandID(it, path), title, path, path+" "+it.ID, key, func() {
			if it.IsEnabled() {
				it.Click(it, w.win)
			}
		})
	}
}

func (w *workspace) editorCommands(a *actions) {
	a.add("selection.single", "Single Selection", "Selection", "selection", ui.KeyShortcut{}, func() {
		if n := w.active(); n != nil {
			n.singleSelection()
		}
	})

	a.add("selection.skipNext", "Quick Skip Next", "Selection", "selection skip occurrence", ui.KeyShortcut{}, func() {
		if n := w.active(); n != nil {
			n.skipNext()
		}
	})
	keys := map[editor.Command]ui.KeyShortcut{}
	for _, b := range editor.DefaultBindings() {
		if b.ThenKey == ui.KeyUnknown && keys[b.Command].IsZero() {
			keys[b.Command] = ui.KeyShortcut{Mods: b.Mods, Key: b.Key}
		}
	}
	for _, b := range selectionBindings {
		keys[b.Command] = ui.KeyShortcut{Mods: b.Mods, Key: b.Key}
	}
	// Ctrl+Shift+L now splits lines. Find All still selects every match.
	keys[editor.SelectAllMatches] = ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF3}
	for cmd := editor.MoveLeft; cmd <= editor.ToggleLineNumbers; cmd++ {
		// The app owns Find and wrap. Diff and language-server actions
		// need providers the plain-text editor does not install.
		switch cmd {
		case editor.Find, editor.FindReplace, editor.FindNext, editor.FindPrevious, editor.UseSelectionForFind, editor.FindInSelection, editor.GoToLine,
			editor.GoToDefinition, editor.ShowCompletions, editor.ShowHover, editor.NextHunk, editor.PreviousHunk, editor.RevertHunk, editor.ToggleSoftWrap:
			continue
		}
		var name strings.Builder
		for i, r := range cmd.String() {
			if i > 0 && (unicode.IsUpper(r) || unicode.IsDigit(r)) {
				name.WriteByte(' ')
			}
			if i == 0 {
				r = unicode.ToUpper(r)
			}
			name.WriteRune(r)
		}
		title, group := name.String(), "Editor"
		if label, ok := selectionTitles[cmd]; ok {
			title, group = label, "Selection"
		}
		a.add("editor."+cmd.String(), title, group, group+" "+name.String()+" "+sublimeKeywords[cmd], keys[cmd], func() {
			if n := w.active(); n != nil {
				n.code.Run(cmd)
			}
		})
	}
}

func (w *workspace) setFont(family string) {
	// Change the font the active tab actually displays. Paper can override
	// the editor face even when its settings panel is closed.
	if n := w.active(); n != nil && n.paper {
		if family == "" {
			family = defaultPaper().Font
		}
		w.setPaperFont(family)
		return
	}
	g := w.group()
	w.appearance().FontFamily = family
	g.touch()
	g.redraw()
}

func (w *workspace) fontPalette(label string) *command.State {
	p := command.NewState()
	p.Label = label
	p.Placeholder = "Search installed fonts…"
	fonts := ui.NewSignalFunc[[]command.Item](nil, nil)
	post := ui.Current().Post
	ui.Watch(p.Open.Get, func(open, _ bool) {
		if !open || len(fonts.Peek()) != 0 {
			return
		}
		go func() {
			items := []command.Item{{ID: "default", Title: "Default Font"}}
			for _, f := range ui.FontFamilies() {
				detail := "Proportional"
				if f.Monospaced {
					detail = "Monospaced"
				}
				items = append(items, command.Item{ID: "font:" + f.Name, Title: f.Name, Detail: detail, Keywords: detail})
			}
			post(func() { fonts.Set(items) })
		}()
	})
	command.Palette(p, fonts, func(id string) {
		name, ok := strings.CutPrefix(id, "font:")
		if !ok {
			name = ""
		}
		w.setFont(name)
	})
	return p
}
