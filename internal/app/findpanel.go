package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// findPanel is the Find and Replace panel at the bottom of a window, as
// Sublime Text's: the options on the left (regular expression, match case,
// whole word, in selection), the fields in the middle and the buttons on
// the right. The editor does the searching; RenderFindBar hands its find
// bar to the panel, which shows below the text instead of over it.
type findPanel struct {
	// bar is the editor's find bar while it is open, nil while it is
	// closed.
	bar *ui.Signal[*editor.FindBar]
	// replace is the replacement as typed: with a regular expression, \1
	// and \n mean what they mean in Sublime Text (replacementFor).
	replace *ui.Signal[string]
	// act is what a menu item asked of the find bar, done once it opens.
	act func(*editor.FindBar)
}

func newFindPanel() findPanel {
	return findPanel{bar: ui.NewSignal[*editor.FindBar](nil), replace: ui.NewSignal("")}
}

// renderFindBar takes the editor's find bar for the panel, while it is
// open, and leaves the editor's own place for it empty.
func (n *note) renderFindBar(bar ui.Element, f *editor.FindBar) {
	bar.Hidden(true)
	c := ui.Current()
	c.Post(func() {
		n.find.bar.Set(f)
		if act := n.find.act; act != nil {
			n.find.act = nil
			n.findAct(f, act)
		}
	})
	ui.OnCleanup(func() {
		c.Post(func() {
			if n.find.bar.Peek() == f {
				n.find.bar.Set(nil)
			}
		})
	})
}

// findAct does act on the find bar f, with the replacement as typed.
func (n *note) findAct(f *editor.FindBar, act func(*editor.FindBar)) {
	f.Replacement().Set(replacementFor(n.find.replace.Peek(), f.Regexp().Peek()))
	act(f)
}

// findCommand runs a command of the Find menu in n's editor, and act on
// its find bar, when not nil, at once when it is open, else as it opens.
func (n *note) findCommand(cmd editor.Command, act func(*editor.FindBar)) {
	if cmd != editor.NoCommand {
		n.code.Run(cmd)
	}
	if act == nil {
		return
	}
	if f := n.find.bar.Peek(); f != nil {
		n.findAct(f, act)
		return
	}
	n.find.act = act
}

// replacementFor returns the replacement the editor expands for what was
// typed: with a regular expression, \1 to \9 and \0 are the groups, as
// $1 and $0 are, \n and \t a newline and a tab, and \\ a backslash.
// $1, ${name} and $$ keep their meaning. Plain text is replaced as typed.
func replacementFor(typed string, regex bool) string {
	if !regex || !strings.Contains(typed, "\\") {
		return typed
	}
	var b strings.Builder
	for i := 0; i < len(typed); i++ {
		c := typed[i]
		if c != '\\' || i+1 == len(typed) {
			b.WriteByte(c)
			continue
		}
		i++
		switch d := typed[i]; {
		case d >= '0' && d <= '9':
			b.WriteString("${" + string(d) + "}")
		case d == 'n':
			b.WriteByte('\n')
		case d == 't':
			b.WriteByte('\t')
		case d == '\\':
			b.WriteByte('\\')
		case d == '$':
			b.WriteString("$$")
		default:
			b.WriteByte('\\')
			b.WriteByte(d)
		}
	}
	return b.String()
}

// findPanelView makes the panel while the editor's find bar is open.
func (n *note) findPanelView() {
	ui.DynamicOn(n.find.bar.Get, func(f *editor.FindBar) {
		if f != nil {
			n.findPanel(f)
		}
	})
}

// findPanel makes the panel of the find bar f.
func (n *note) findPanel(f *editor.FindBar) {
	t := ui.Untrack(ui.Current().Theme)
	regex := f.Regexp()
	// The editor replaces with what was typed, as Sublime Text reads it.
	ui.Watch(func() string { return replacementFor(n.find.replace.Get(), regex.Get()) },
		func(v, _ string) { f.Replacement().Set(v) })
	// count is the number of matches, following the query, its options and
	// the text.
	count := func() int {
		f.Status().Get()
		k, _ := f.Matches()
		return k
	}
	small := s.FontSize(t.FontSize - 1)

	tips := map[string]string{"Regular expression": "findPanel.regex", "Match case": "findPanel.case", "Whole word": "findPanel.word", "Find next": "find.next", "Find previous": "find.previous", "Select every match": "findPanel.all", "Show or hide Replace": "find.replace", "Close": "findPanel.close", "Replace this match and find the next": "replacement.replace", "Replace every match, as one undo": "replacement.replaceAll"}
	toggle := func(on *ui.Signal[bool], label, tip string) {
		ui.ToggleBase(on).Label(tip).Tooltip(n.ws.keyTip(tip, tips[tip])).KeepFocus().
			Style(s.Width(t.Space(7)), s.Height(t.Space(7)), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(t.Radius-2), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Checked(s.Background(s.Palette.Accent.Alpha(0.22)), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent))).
			Children(func() { ui.Text(label).Style(small, s.Font("monospace")) })
	}
	button := func(label, tip string, enabled func() bool, fn func()) {
		ui.Button(label).Tooltip(n.ws.keyTip(tip, tips[tip])).Disabled(func() bool { return !enabled() }).KeepFocus().
			Style(s.Padding(t.Space(1), t.Space(2.5)), small).OnClick(fn)
	}
	found := func() bool { return count() > 0 }
	always := func() bool { return true }

	panel := ui.Box().Key("find-panel").Role(ui.RoleToolbar).Label("Find and Replace").
		Style(s.Padding(t.Space(1.5), t.Space(2)), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Columns(s.Tracks(s.FitContent(), s.FitContent(), s.Fr(1), s.FitContent())), s.Gap(t.Space(1.5)), s.Align(s.Center))
	// Sublime Text's keys for the options, while the panel has the
	// keyboard; Escape closes it.
	flip := func(sig *ui.Signal[bool]) func() { return func() { sig.Set(!sig.Peek()) } }
	custom := n.ws != nil && n.ws.group().prefs != nil
	field := func(in *ui.TextInputElement, scope string) *ui.TextInputElement {
		if !custom {
			return in
		}
		return in.OnSubmit(func() {}).OnTextKey(func(ev ui.TextKey) bool {
			return n.ws.route(scope, ui.KeyShortcut{Key: ev.Key, Mods: ev.Mods}, func(id string) bool {
				switch id {
				case "query.next":
					f.Next()
				case "query.previous":
					f.Previous()
				case "replacement.replace":
					f.Replace()
				case "replacement.replaceAll":
					f.ReplaceAll()
				case "findPanel.regex":
					flip(regex)()
				case "findPanel.case":
					flip(f.CaseSensitive())()
				case "findPanel.word":
					flip(f.WholeWord())()
				case "findPanel.close":
					f.Close()
				case "findPanel.all":
					findAll(f)
				default:
					return false
				}
				return true
			})
		})
	}
	if custom {
		panel.OnKey(func(ev ui.KeyEvent) bool { return n.ws.dispatch("find", ui.KeyShortcut{Key: ev.Key, Mods: ev.Mods}) })
	} else {
		panel.OnShortcut(ui.Alt, ui.KeyR, flip(regex)).
			OnShortcut(ui.Alt, ui.KeyC, flip(f.CaseSensitive())).
			OnShortcut(ui.Alt, ui.KeyW, flip(f.WholeWord())).
			OnShortcut(ui.Alt, ui.KeyEnter, func() { findAll(f) }).
			OnShortcut(0, ui.KeyEscape, f.Close)
	}
	panel.Children(func() {
		ui.Row().Style(s.Gap(t.Space(1))).Children(func() {
			toggle(regex, ".*", "Regular expression")
			toggle(f.CaseSensitive(), "Aa", "Match case")
			toggle(f.WholeWord(), "\"\"", "Whole word")
			toggle(f.InSelection(), "[ ]", "In selection")
		})
		ui.Text("Find:").Style(small, s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Grow(1)).Children(func() {
				// The panel shows a moment after the bar opens: it takes the
				// focus as the editor's bar would, the query selected.
				field(f.QueryInput(ui.TextInput(f.Query()).Placeholder("Find").SetTextSelection(0, math.MaxInt)), "query").Label("Find").Invalid(f.Invalid()).AutoFocus().
					Style(small, s.Font("monospace"), s.Width(s.Fill))
			})
			ui.Text(func() string {
				if f.Invalid().Get() {
					if err := f.Err(); err != nil {
						return "Invalid regex: " + regexError(err)
					}
				}
				return f.Status().Get()
			}).Role(ui.RoleStatus).
				Style(s.FontSize(t.FontSize-2), s.FontFeatures("tnum"), s.SingleLine(true), s.MaxWidth(t.Space(60)),
					s.TextColor(func() s.Color {
						if f.Invalid().Get() || f.Query().Get() != "" && count() == 0 {
							return s.Palette.Danger
						}
						return s.Palette.TextMuted
					}))
		})
		ui.Row().Style(s.Gap(t.Space(1))).Children(func() {
			button("Find", "Find next", found, f.Next)
			button("Find Prev", "Find previous", found, f.Previous)
			button("Find All", "Select every match", found, func() { findAll(f) })
			if f.CanReplace() {
				button("⇅", "Show or hide Replace", always, flip(f.Replacing()))
			}
			button("✕", "Close", always, f.Close)
		})
		ui.Show(f.Replacing(), func() {
			ui.Box()
			ui.Text("Replace:").Style(small, s.TextColor(s.Palette.TextMuted))
			hint := func() string {
				if regex.Get() {
					return "Replace (\\1 or $1 for groups, \\n for a newline)"
				}
				return "Replace"
			}
			field(f.ReplacementInput(ui.TextInput(n.find.replace).Placeholder(hint)), "replacement").Label("Replace").
				Style(small, s.Font("monospace"), s.Width(s.Fill))
			ui.Row().Style(s.Gap(t.Space(1))).Children(func() {
				button("Replace", "Replace this match and find the next", found, f.Replace)
				button("Replace All", "Replace every match, as one undo", found, f.ReplaceAll)
			})
		})
	})
}

// findAll selects every match and goes back to the text, which then
// edits them all, as Sublime Text's Find All (Alt+Enter) does.
func findAll(f *editor.FindBar) {
	if count, _ := f.Matches(); count == 0 {
		return
	}
	f.SelectAll()
	f.Close()
}

// regexError is the short reason a regular expression is not one, as
// "missing closing )".
func regexError(err error) string {
	s := err.Error()
	s = strings.TrimPrefix(s, "error parsing regexp: ")
	if i := strings.Index(s, ": `"); i >= 0 {
		s = s[:i]
	}
	return s
}

// findMenu is Sublime Text's Find menu.
func findMenu() *mygo.MenuItem {
	item := func(label, accel string, cmd editor.Command, act func(*editor.FindBar)) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accel, Click: func(_ *mygo.MenuItem, win *mygo.Window) {
			if n := noteOf(win); n != nil {
				n.findCommand(cmd, act)
			}
		}}
	}
	replaceNext := func(f *editor.FindBar) { f.Replacing().Set(true); f.Replace() }
	return &mygo.MenuItem{Label: "Find", Submenu: []*mygo.MenuItem{
		item("Find…", "CmdOrCtrl+F", editor.Find, func(f *editor.FindBar) { f.Replacing().Set(false) }),
		item("Find Next", "F3", editor.FindNext, nil),
		item("Find Previous", "Shift+F3", editor.FindPrevious, nil),
		item("Find All", "Alt+F3", editor.SelectAllMatches, nil),
		mygo.Separator(),
		item("Replace…", "CmdOrCtrl+H", editor.FindReplace, nil),
		item("Replace Next", "CmdOrCtrl+Shift+H", editor.FindReplace, replaceNext),
		mygo.Separator(),
		item("Use Selection for Find", "CmdOrCtrl+E", editor.UseSelectionForFind, nil),
		item("Find in Selection", "", editor.FindInSelection, nil),
		mygo.Separator(),
		item("Go to Line…", "CmdOrCtrl+G", editor.GoToLine, nil),
		mygo.Separator(),
		{Label: searchNotesLabel, Accelerator: "CmdOrCtrl+Shift+F", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
			if w := workspaceOf(win); w != nil {
				w.searchNotes()
			}
		}},
	}}
}
