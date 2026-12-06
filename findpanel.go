package main

import (
	"strings"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// findPanel is the Find and Replace panel at the bottom of a window, as
// Sublime Text's: the options on the left (regular expression, match case,
// whole word, in selection), the fields in the middle and the buttons on
// the right. The editor does the searching; RenderFindBar hands its find
// bar to the panel, which builds it below the text instead of over it.
type findPanel struct {
	// bar is the editor's find bar of this build, nil while it is closed.
	// It is set as the editor builds and used once the panel builds, later
	// in the same pass, never kept for the next.
	bar *editor.FindBar
	// replace is the replacement as typed: with a regular expression, \1
	// and \n mean what they mean in Sublime Text (replacementFor).
	replace string
	// act is what a menu item asked of the find bar, done as the editor
	// builds it next.
	act func(*editor.FindBar)
}

// renderFindBar takes the editor's find bar for the panel and leaves the
// editor's own place for it empty.
func (n *note) renderFindBar(_ *ui.Context, bar ui.Element, f *editor.FindBar) {
	bar.Size(0, 0)
	n.find.bar = f
	if act := n.find.act; act != nil {
		n.find.act = nil
		*f.Replacement() = replacementFor(n.find.replace, *f.Regexp())
		act(f)
	}
}

// findCommand runs a command of the Find menu in n's editor, and act on
// its find bar once it opens, when not nil.
func (n *note) findCommand(cmd editor.Command, act func(*editor.FindBar)) {
	if cmd != editor.NoCommand {
		n.code.Run(cmd)
	}
	n.find.act = act
	n.ws.redraw()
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

// findPanelView builds the panel while the editor's find is open.
func (n *note) findPanelView(c *ui.Context) {
	f := n.find.bar
	n.find.bar = nil
	if f == nil {
		return
	}
	t := c.Theme()
	regex := f.Regexp()
	*f.Replacement() = replacementFor(n.find.replace, *regex)
	count, _ := f.Matches()
	replacing := f.Replacing()

	toggle := func(key string, on *bool, label, tip string) {
		b := ui.ToggleBase(c.Key(key), on).Size(t.Space(7), t.Space(7)).Center().Radius(t.Radius-2).
			Border(1, t.Border).Label(tip).Tooltip(tip).KeepFocus()
		if *on {
			b.Background(t.Accent.Alpha(0.22)).Border(1, t.Accent).TextColor(t.Accent)
		}
		b.Children(func() { ui.Text(c, label).FontSize(t.FontSize - 1).Font("monospace") })
	}
	button := func(key, label, tip string, enabled bool) bool {
		return ui.Button(c.Key(key), label).Padding(t.Space(1), t.Space(2.5)).FontSize(t.FontSize - 1).
			Tooltip(tip).Disabled(!enabled).KeepFocus().Clicked()
	}
	field := func(key string, value *string, placeholder string, invalid bool, input func(ui.Element) ui.Element) {
		in := ui.TextInput(c.Key(key), value).Placeholder(placeholder).Label(placeholder).
			FontSize(t.FontSize - 1).Font("monospace").Invalid(invalid).FillWidth()
		input(in)
	}

	ui.Box(c).Key("find-panel").Role(ui.RoleToolbar).Label("Find and Replace").
		Padding(t.Space(1.5), t.Space(2)).Background(t.Surface).Border(1, t.Border).
		Grid().ColumnTracks(ui.FitContent(), ui.FitContent(), ui.Fr(1), ui.FitContent()).
		Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
		// Sublime Text's keys for the options, while the panel has the
		// keyboard.
		c.OnShortcut(ui.Alt, ui.KeyR, func() { *regex = !*regex })
		c.OnShortcut(ui.Alt, ui.KeyC, func() { *f.CaseSensitive() = !*f.CaseSensitive() })
		c.OnShortcut(ui.Alt, ui.KeyW, func() { *f.WholeWord() = !*f.WholeWord() })
		c.OnShortcut(ui.Alt, ui.KeyEnter, func() { findAll(f) })

		ui.Row(c).Gap(t.Space(1)).Children(func() {
			toggle("find-regex", regex, ".*", "Regular expression (Alt+R)")
			toggle("find-case", f.CaseSensitive(), "Aa", "Match case (Alt+C)")
			toggle("find-word", f.WholeWord(), "\"\"", "Whole word (Alt+W)")
			toggle("find-sel", f.InSelection(), "[ ]", "In selection")
		})
		ui.Text(c, "Find:").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Children(func() {
				field("find-query", f.Query(), "Find", f.Err() != nil, f.QueryInput)
			})
			status, color := f.Status(), t.TextMuted
			if err := f.Err(); err != nil {
				status, color = "Invalid regex: "+regexError(err), t.Danger
			} else if *f.Query() != "" && count == 0 {
				color = t.Danger
			}
			ui.Text(c, status).FontSize(t.FontSize - 2).TextColor(color).FontFeatures("tnum").
				SingleLine().MaxWidth(t.Space(60)).Role(ui.RoleStatus)
		})
		ui.Row(c).Gap(t.Space(1)).Children(func() {
			if button("find-next", "Find", "Find next (Enter, F3)", count > 0) {
				f.Next()
			}
			if button("find-prev", "Find Prev", "Find previous (Shift+Enter, Shift+F3)", count > 0) {
				f.Previous()
			}
			if button("find-all", "Find All", "Select every match (Alt+Enter)", count > 0) {
				findAll(f)
			}
			if f.CanReplace() && button("find-toggle-replace", "⇅", "Show or hide Replace (Ctrl+H)", true) {
				f.SetReplacing(!replacing)
			}
			if button("find-close", "✕", "Close (Esc)", true) {
				f.Close()
			}
		})
		if replacing {
			ui.Box(c)
			ui.Text(c, "Replace:").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			hint := "Replace"
			if *regex {
				hint = "Replace (\\1 or $1 for groups, \\n for a newline)"
			}
			field("find-replace", &n.find.replace, hint, false, f.ReplacementInput)
			ui.Row(c).Gap(t.Space(1)).Children(func() {
				if button("find-replace-one", "Replace", "Replace this match and find the next (Enter)", count > 0) {
					f.Replace()
				}
				if button("find-replace-all", "Replace All", "Replace every match, as one undo (Ctrl+Enter)", count > 0) {
					f.ReplaceAll()
				}
			})
		}
	})
	// What the panel did shows once the editor builds again.
	c.Invalidate()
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
	replaceNext := func(f *editor.FindBar) { f.SetReplacing(true); f.Replace() }
	return &mygo.MenuItem{Label: "Find", Submenu: []*mygo.MenuItem{
		item("Find…", "CmdOrCtrl+F", editor.Find, func(f *editor.FindBar) { f.SetReplacing(false) }),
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
	}}
}
