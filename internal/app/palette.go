package app

import (
	"runtime"
	"slices"
	"strconv"
	"strings"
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
	ui.Shortcut(ui.Cmd, ui.KeyP, openFiles)
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyP, w.togglePaper)
	// macOS keeps the native Window menu and its Cmd+M accelerator.
	if runtime.GOOS != "darwin" {
		ui.Shortcut(ui.Cmd, ui.KeyM, func() {
			if w.win != nil {
				w.win.Minimize()
			}
		})
	}
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyP, func() {
		list = w.commands(openFiles, openFonts)
		commands.Open.Set(true)
	})
	command.Palette(commands, func() []command.Item {
		if commands.Query.Get() == "" {
			return list.idle
		}
		return list.items
	}, func(id string) {
		i, err := strconv.Atoi(id)
		if err == nil && i >= 0 && i < len(list.run) {
			g := w.group()
			g.recentCommands.remember(list.items[i].Title)
			g.touch()
			list.run[i]()
		}
	})
	for _, c := range conversions {
		if !c.key.IsZero() {
			ui.Shortcut(c.key.Mods, c.key.Key, func() { w.convert(c) })
		}
	}
}

type actions struct {
	items []command.Item
	idle  []command.Item // empty query, with recent commands first
	run   []func()
}

// Palette IDs are indexes into the actions available in this window.
// Remember command names instead, never indexes or closures from old tabs.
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
			if rows[i].Title == title {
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

func (a *actions) add(title, detail, keywords string, key ui.KeyShortcut, run func()) {
	a.items = append(a.items, command.Item{
		ID: strconv.Itoa(len(a.items)), Title: title, Detail: detail, Keywords: keywords, Shortcut: key,
	})
	a.run = append(a.run, run)
}

func (w *workspace) commands(openFiles, openFonts func()) actions {
	var a actions
	a.add("Quick Open…", "Search files and tabs by name", "file switch goto open recent", ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyP}, openFiles)
	a.add("Paper Mode", "Toggle notebook paper for this tab", "notebook handwriting giấy vở ô ly", ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyP}, w.togglePaper)
	a.add("Paper Settings…", "Choose ruling, ink and handwriting", "paper mode notebook grid handwriting dòng kẻ ô ly màu mực", ui.KeyShortcut{}, func() {
		if n := w.active(); n != nil {
			n.setPaper(true, true)
		}
	})
	scope := "normal windows"
	if w.sticky {
		scope = "sticky notes"
	}
	mode := "Editor"
	if n := w.active(); n != nil && n.paper {
		mode = "Paper Mode"
	}
	a.add("Change Font…", mode+" font for "+scope, "font family typeface", ui.KeyShortcut{}, openFonts)
	a.add("Reset Font", "Restore "+mode+" font for "+scope, "font family", ui.KeyShortcut{}, func() { w.setFont("") })
	if menu != nil {
		w.menuCommands(&a, menu.Items(), "")
	}
	if n := w.active(); n != nil {
		if f := n.find.bar.Peek(); f != nil {
			find := func(title string, run func()) {
				a.add(title, "Find and Replace", "search", ui.KeyShortcut{}, func() {
					if n.find.bar.Peek() == f && w.active() == n {
						run()
					}
				})
			}
			find("Close Find Panel", f.Close)
			find("Toggle Regular Expression", func() { f.Regexp().Set(!f.Regexp().Peek()) })
			find("Toggle Match Case", func() { f.CaseSensitive().Set(!f.CaseSensitive().Peek()) })
			find("Toggle Whole Word", func() { f.WholeWord().Set(!f.WholeWord().Peek()) })
			if f.Replacing().Peek() {
				find("Replace All", f.ReplaceAll)
			}
		}
		for _, act := range w.tabActions(n, ui.Current()) {
			if act.disabled || act.name == "" || act.name == "Close" || act.name == "Close All" {
				continue
			}
			a.add(act.name, "Tab", "file tab", ui.KeyShortcut{}, func() {
				if w.active() == n {
					act.run()
				}
			})
		}
	}
	if w.sticky {
		for _, color := range noteColors {
			a.add("Note Color · "+color.label, "Sticky Note", "sticky", ui.KeyShortcut{}, func() { w.setColor(color.id) })
		}
	}
	for _, t := range transformations {
		aliases := strings.ReplaceAll(t.name, "→", "->") + " " + t.aliases
		a.add(t.name, "Text · Selection or entire document", "convert text "+aliases, ui.KeyShortcut{}, func() {
			if n := w.active(); n != nil {
				n.transform(t.apply)
			}
		})
	}
	for _, c := range conversions {
		detail := "Encoding · Convert text and set the save encoding"
		if c.decode != nil {
			detail = "Decode · Save to another file"
		}
		aliases := strings.ReplaceAll(c.name, "→", "->") + " " + c.source + " " + c.target
		a.add(c.name, detail, "convert code encoding "+aliases, c.key, func() { w.convert(c) })
	}
	w.editorCommands(&a)
	w.editCommands(&a, ui.Current())
	if w.win != nil {
		a.add("Minimize Window", "Window", "", ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyM}, w.win.Minimize)
		a.add("Close Window", "Window", "", ui.KeyShortcut{}, w.win.Close)
		a.add("Toggle Full Screen", "Window", "", ui.KeyShortcut{}, w.win.ToggleFullScreen)
		a.add("Quit "+appName, "File", "exit", ui.KeyShortcut{}, mygo.App.Quit)
	}
	a.idle = w.group().recentCommands.first(a.items)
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
		if it.Click == nil {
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
		a.add(title, path, path+" "+it.ID, key, func() {
			if it.IsEnabled() {
				it.Click(it, w.win)
			}
		})
	}
}

func (w *workspace) editorCommands(a *actions) {
	a.add("Single Selection", "Selection", "selection", ui.KeyShortcut{}, func() {
		if n := w.active(); n != nil {
			n.singleSelection()
		}
	})
	chord := ui.ShortcutText(ui.Cmd, ui.KeyK) + ", " + ui.ShortcutText(ui.Cmd, ui.KeyD)
	a.add("Quick Skip Next", "Selection · "+chord, "selection skip occurrence", ui.KeyShortcut{}, func() {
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
		a.add(title, group, group+" "+name.String()+" "+sublimeKeywords[cmd], keys[cmd], func() {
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
