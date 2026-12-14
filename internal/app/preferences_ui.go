package app

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (w *workspace) openPreferences(keys bool) {
	p := w.group().prefs
	if p == nil {
		w.showError("Preferences unavailable", fmt.Errorf("cannot access the user data folder"))
		return
	}
	p.g.saveOptions()
	if keys {
		p.page.Set(shortcutsFile)
	} else {
		p.page.Set(settingsFile)
	}
	if p.window != nil {
		p.window.Invalidate()
		p.window.Show()
		p.window.Focus()
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{Title: "Preferences · " + appName, Width: 980, Height: 680, MinWidth: 780, MinHeight: 520, StateKey: "preferences", AutoHideMenuBar: true, Content: ui.View(p.view)})
	p.window = win
	// A key being recorded must never trigger an action in a document.
	empty := mygo.NewMenu(nil)
	win.SetMenu(empty)
	restore := func() {}
	if runtime.GOOS == "darwin" {
		// The menu on macOS belongs to the app, even in this auxiliary window.
		restore = func() {
			if mygo.App.Menu() == empty {
				mygo.App.SetMenu(menu)
			}
		}
		win.OnFocus(func() { mygo.App.SetMenu(empty) })
		win.OnBlur(restore)
		mygo.App.SetMenu(empty)
	}
	win.OnClosed(func() { restore(); p.window = nil })
}

func (p *preferences) openJSON(i int) {
	if w, n := p.g.find(p.path(i)); n != nil && w.win != nil {
		w.choose(n)
		w.win.Show()
		w.win.Focus()
		return
	}
	w := p.g.openFiles([]string{p.path(i)})
	if w.win != nil {
		w.win.Show()
		w.win.Focus()
	}
}

func (p *preferences) defaultsJSON(i int) []byte {
	if i == 0 {
		v := p.defaults()
		v["version"] = 1
		return jsonBytes(v)
	}
	f := keyFile{Version: 1}
	for _, c := range p.keys.list {
		e := keyEntry{Command: c.id, Scope: c.scope, Keys: []string{}}
		for _, k := range p.keys.defaults[c.id] {
			e.Keys = append(e.Keys, k.text())
		}
		f.Bindings = append(f.Bindings, e)
	}
	return jsonBytes(f)
}

func (p *preferences) fileIndex(path string) int {
	for i := range configNames {
		if strings.EqualFold(path, p.path(i)) {
			return i
		}
	}
	return -1
}

func (p *preferences) jsonView(i int, edit func()) {
	left := newEditor(string(p.defaultsJSON(i)))
	left.ReadOnly = true
	left.Buffer.SetLanguage(languageFor("defaults.json"))
	left.SoftWrap = true
	jump := func() {
		if id := p.anchor[i].Peek(); id != "" {
			if at := strings.Index(left.Buffer.String(), strconv.Quote(id)); at >= 0 {
				left.Select(at, at+len(id)+2)
			}
		}
	}
	jump()
	ui.Watch(p.anchor[i].Get, func(string, string) { jump() })
	ui.Row().Style(s.Padding(8, 12), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.Surface)).Children(func() {
		ui.Text("Defaults  /  Read only").Style(s.Width(s.Percent(40)), s.TextColor(s.Palette.TextMuted))
		ui.Text(configNames[i]+"  /  User").Style(s.Grow(1), s.FontWeight(s.Semibold))
		ui.Button("Preferences").OnClick(func() {
			if w := p.g.target(); w != nil {
				w.openPreferences(i == 1)
			}
		})
	})
	ui.Show(func() bool { p.version.Get(); return p.problem[i] != "" }, func() {
		ui.Text(func() string { p.version.Get(); return p.problem[i] }).Style(s.TextColor(s.Palette.Danger), s.Padding(6, 12))
	})
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Percent(40)), s.Height(s.Fill), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
			editor.View(left).Key("read-only-defaults").Style(s.Width(s.Fill), s.Height(s.Fill))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(edit)
	})
}

func caption(text string) {
	ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}

func prefHeading(text string) {
	ui.Text(text).Style(s.FontWeight(s.Semibold), s.FontSize(14))
}

func divider() { ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border)) }

func spacer() { ui.Box().Style(s.Grow(1)) }

func keycap(text string) {
	ui.Text(text).Style(s.NoShrink(true), s.FontSize(12), s.FontWeight(s.Semibold), s.Background(s.Palette.Surface), s.BorderWidth(1, 1, 2, 1), s.BorderColor(s.Palette.Border), s.Radius(5), s.Padding(4, 8))
}

type preferenceRow struct {
	id, label, group, value, keywords string
	modified                          bool
}

type preferenceBrowser struct {
	*preferences
	index                            int
	query, filter, selected, message *ui.Signal[string]
}

func (p *preferences) view() {
	ctx := ui.Current()
	ui.Watch(func() windowLook { return windowLook{lookID.Get(), "", ctx.Preferences()} }, func(l, _ windowLook) { ctx.SetTheme(windowTheme(l.id, "", l.prefs)) })
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if p.window != nil {
				p.window.Close()
			}
		})
		ui.Row().Style(s.Padding(16, 20), s.Align(s.Center), s.Gap(10), s.Background(s.Palette.Surface)).Children(func() {
			ui.Text("Preferences").Style(s.FontSize(19), s.FontWeight(s.Semibold), s.Margin(0, 16, 0, 0))
			ui.Segmented(p.page, "Settings", "Keyboard Shortcuts").Label("Preferences page")
			spacer()
			ui.Button("Open folder").Tooltip(p.dir).OnClick(func() { go mygo.Shell.OpenPath(p.dir) })
			ui.Button("Edit JSON").OnClick(func() { p.openJSON(p.page.Peek()) })
		})
		divider()
		ui.DynamicOn(p.page.Get, func(i int) {
			b := &preferenceBrowser{p, i, ui.NewSignal(""), ui.NewSignal("All"), ui.NewSignal(""), ui.NewSignal("")}
			b.body()
		})
	})
}

func (b *preferenceBrowser) rows() []preferenceRow {
	b.version.Get()
	query := strings.Fields(strings.ToLower(b.query.Get()))
	filter := b.filter.Get()
	var rows []preferenceRow
	add := func(r preferenceRow) {
		if filter != "All" && filter != "Modified" && filter != "Unbound" && filter != r.group {
			return
		}
		if filter == "Modified" && !r.modified || filter == "Unbound" && r.value != "" {
			return
		}
		text := strings.ToLower(r.label + " " + r.id + " " + r.group + " " + r.value + " " + r.keywords)
		for _, q := range query {
			if !strings.Contains(text, q) {
				return
			}
		}
		rows = append(rows, r)
	}
	if b.index == settingsFile {
		for _, d := range b.defs {
			v := b.current[d.key]
			add(preferenceRow{d.key, d.label, d.category, fmt.Sprint(v), d.hint, v != d.initial})
		}
	} else {
		for _, c := range b.keys.list {
			ks := b.keys.active[c.id]
			var names []string
			for _, k := range ks {
				names = append(names, k.String())
			}
			add(preferenceRow{c.id, c.title, c.scope, strings.Join(names, "  /  "), c.keywords, !slices.Equal(ks, b.keys.defaults[c.id])})
		}
	}
	return rows
}

func (b *preferenceBrowser) body() {
	rows := ui.NewMemoFunc(b.rows, slices.Equal[[]preferenceRow])
	selected := ui.NewMemo(func() string {
		items := rows.Get()
		id := b.selected.Get()
		if len(items) == 0 {
			return ""
		}
		for _, r := range items {
			if r.id == id {
				return id
			}
		}
		return items[0].id
	})
	ui.Watch(selected.Get, func(id, _ string) { b.selected.Set(id); b.anchor[b.index].Set(id); b.message.Set("") })
	filters := []string{"All", "Modified"}
	placeholder := "Search settings or JSON keys"
	if b.index == 1 {
		filters = append(filters, "Unbound")
		placeholder = "Search commands or keys, e.g. Ctrl+D"
		for _, c := range b.keys.list {
			if !slices.Contains(filters, c.scope) {
				filters = append(filters, c.scope)
			}
		}
	} else {
		for _, d := range b.defs {
			if !slices.Contains(filters, d.category) {
				filters = append(filters, d.category)
			}
		}
	}
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Percent(42)), s.Height(s.Fill), s.Padding(14, 12, 6), s.Gap(10), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).Children(func() {
			search := ui.SearchField(b.query).Placeholder(placeholder)
			search.Label(placeholder).AutoFocus().Style(s.Width(s.Fill))
			ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Select(b.filter, filters).Label("Filter").Style(s.Grow(1))
				ui.Text(func() string {
					if len(rows.Get()) == 1 {
						return "1 result"
					}
					return fmt.Sprintf("%d results", len(rows.Get()))
				}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.List(rows, func(r preferenceRow) string { return r.id }, func(r preferenceRow, row ui.ListRow) {
				ui.Column().Style(s.Padding(9, 10), s.Gap(4), s.Width(s.Fill)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
						if r.modified {
							ui.Box().Tooltip("Modified").Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Accent))
						}
						ui.Text(r.label).Style(s.SingleLine(true), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0)).TooltipTruncated()
					})
					value := r.value
					if value == "" {
						if b.index == 1 {
							value = "Unbound"
						} else {
							value = "Default"
						}
					}
					ui.Text(r.group+"   ·   "+value).Style(s.FontSize(12), s.SingleLine(true), s.Opacity(.82)).TooltipTruncated()
				})
			}).Select(b.selected).RowLabel(func(r preferenceRow) string { return r.label }).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(18, 22), s.Gap(10)).Children(func() {
					type detail struct {
						id       string
						revision uint64
					}
					ui.DynamicOn(func() detail { return detail{selected.Get(), b.version.Get()} }, func(d detail) {
						if d.id == "" {
							prefHeading("No matches")
							caption("Try a shorter search or clear the filter.")
							return
						}
						if b.index == 1 {
							b.shortcutDetail(b.keys.info[d.id])
							return
						}
						for _, def := range b.defs {
							if def.key == d.id {
								b.settingDetail(def)
								return
							}
						}
					})
				})
			})
			divider()
			ui.Row().Style(s.Padding(10, 14), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					b.version.Get()
					if err := b.problem[b.index]; err != "" {
						return err
					}
					if msg := b.message.Get(); msg != "" {
						return msg
					}
					return configNames[b.index] + "   ·   Changes apply to all windows"
				}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(func() s.Color {
					b.version.Get()
					if b.problem[b.index] != "" || b.message.Get() != "" {
						return s.Palette.Danger
					}
					return s.Palette.TextMuted
				}))
				b.recovery()
				ui.Button("Reload").OnClick(func() {
					data, err := readConfig(b.path(b.index))
					if err != nil {
						b.message.Set(err.Error())
						return
					}
					b.read(b.index, data)
					b.message.Set("")
				})
			})
		})
	})
}

func (b *preferenceBrowser) title(category, label, id string) {
	ui.Text(strings.ToUpper(category)).Style(s.TextColor(s.Palette.Accent), s.FontSize(11), s.FontWeight(s.Bold))
	ui.Text(label).Style(s.FontSize(21), s.FontWeight(s.Semibold))
	ui.Text(id).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Tooltip("Copy JSON key").OnClick(func() { ui.Current().WriteClipboard(id) })
	divider()
}

func (b *preferenceBrowser) commit(doc any) {
	before := b.raw[b.index]
	if err := b.edit(b.index, doc); err != nil {
		b.message.Set(err.Error())
		return
	}
	b.message.Set("")
	after := b.raw[b.index]
	ctx := ui.Current()
	ctx.ToastAction("Saved "+configNames[b.index], "Undo", func() {
		if !slices.Equal(b.raw[b.index], after) {
			ctx.Toast("Preferences changed again. Undo skipped.")
			return
		}
		if err := b.save(b.index, before); err != nil {
			ctx.Toast(err.Error())
		}
	})
}

func (b *preferenceBrowser) settingDetail(d setting) {
	b.title(d.category, d.label, d.key)
	ui.Text(d.hint)
	v := b.current[d.key]
	change := func(value any) {
		if err := d.validate(value); err != nil {
			b.message.Set(err.Error())
			return
		}
		vals := b.capture()
		vals[d.key] = value
		b.commit(b.overrides(vals))
	}
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		switch {
		case len(d.choices) > 0:
			sel := ui.NewSignal(v.(string))
			ui.SelectNamed(sel, d.choices, func(x string) string {
				if x == "" {
					return "None"
				}
				return strings.ToUpper(x[:1]) + x[1:]
			}).Label(d.label).Style(s.Grow(1)).OnChange(func() { change(sel.Peek()) })
		case v == true || v == false:
			on := ui.NewSignal(v.(bool))
			ui.Switch(on, "Enabled").Label(d.label).OnChange(func() { change(on.Peek()) })
		default:
			input := ui.NewSignal(fmt.Sprint(v))
			submit := func() {
				if _, numeric := v.(float64); numeric {
					x, err := strconv.ParseFloat(input.Peek(), 64)
					if err != nil || !(x >= d.min && x <= d.max) {
						b.message.Set(fmt.Sprintf("Enter a number from %g to %g", d.min, d.max))
						return
					}
					change(x)
				} else {
					change(strings.TrimSpace(input.Peek()))
				}
			}
			ui.TextInput(input).OnSubmit(submit).Label(d.label).Style(s.Grow(1), s.MinWidth(0))
			ui.PrimaryButton("Apply").OnClick(submit)
		}
	})
	initial := fmt.Sprint(d.initial)
	if initial == "" {
		initial = "None"
	}
	if _, ok := v.(float64); ok {
		caption(fmt.Sprintf("Range   %g – %g", d.min, d.max))
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		caption("Default   " + initial)
		spacer()
		ui.Button("Reset").Disabled(v == d.initial).OnClick(func() { change(d.initial) })
	})
	if strings.Contains(d.key, "font") || strings.HasSuffix(d.key, ".ink") || strings.HasSuffix(d.key, ".sheet") || d.key == "appearance.theme" {
		divider()
		caption("Preview")
		a := b.g.normal
		if strings.HasPrefix(d.key, "sticky.") {
			a = b.g.sticky
		}
		font, size := a.FontFamily, a.FontSize
		if size == 0 {
			size = defaultTextSize
		}
		bg, fg := s.Palette.Surface, s.Palette.Text
		if strings.Contains(d.key, ".paper.") {
			font, size = a.Paper.Font, float32(a.Paper.Size)
			bg, fg = s.Hex(a.Paper.Sheet), s.Hex(a.Paper.Ink)
		}
		ui.Text("Aa  The quick brown fox\n0123456789  { }  [ ]").Style(s.Font(font), s.FontSize(size), s.Background(bg), s.TextColor(fg), s.Padding(16), s.Radius(8), s.Width(s.Fill))
	}
}

func (b *preferenceBrowser) recovery() {
	open := ui.NewSignal(false)
	restore := ui.NewSignal(false)
	ui.Button("More").Label("Recovery options").Menu(func(m *ui.Menu) {
		m.Item("Restore backup…").OnClick(func() { restore.Set(true); open.Set(true) })
		m.Item("Reset this file…").OnClick(func() { restore.Set(false); open.Set(true) })
	})
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Width(390), s.Gap(16), s.Padding(20)).Children(func() {
			title := "Reset " + configNames[b.index] + "?"
			if restore.Peek() {
				title = "Restore " + configNames[b.index] + " from backup?"
			}
			prefHeading(title)
			ui.Text("This replaces all overrides in this file. Your current file will be backed up first.")
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button("Cancel").OnClick(func() { open.Set(false) })
				ui.PrimaryButton("Continue").OnClick(func() {
					open.Set(false)
					data := b.empty(b.index)
					var err error
					if restore.Peek() {
						data, err = os.ReadFile(b.path(b.index) + ".bak")
					}
					if err == nil {
						err = b.save(b.index, data)
					}
					if err != nil {
						ui.Current().Toast(err.Error())
						return
					}
					b.message.Set("")
					ui.Current().Toast("Updated " + configNames[b.index])
				})
			})
		})
	})
}
