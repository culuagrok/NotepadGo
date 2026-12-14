package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func conflictNames(cs []commandInfo) string {
	var names []string
	for _, c := range cs {
		names = append(names, c.title)
	}
	return strings.Join(names, ", ")
}

func (b *preferenceBrowser) shortcutDetail(c commandInfo) {
	m := b.keys
	id := c.id
	b.title(c.scope+" shortcuts", c.title, id)
	keys := m.active[id]
	draft := ui.NewSignal("")
	index := ui.NewSignal(0)
	reset := ui.NewSignal(false)
	first, second := ui.NewSignal(ui.KeyShortcut{}), ui.NewSignal(ui.KeyShortcut{})
	ui.Watch(func() shortcut { return shortcut{first.Get(), second.Get()} }, func(k, _ shortcut) { reset.Set(false); draft.Set(k.text()) })
	pick := func(k shortcut) {
		reset.Set(false)
		first.Set(k.first)
		second.Set(k.second)
		draft.Set(k.text())
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		prefHeading("Assigned keys")
		spacer()
		ui.Button("Reset").Disabled(slices.Equal(keys, m.defaults[id])).OnClick(func() { reset.Set(true); draft.Set("") })
	})
	if len(keys) == 0 {
		caption("Unbound · Choose a suggestion or record your own.")
	}
	for i, k := range keys {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			keycap(k.String())
			spacer()
			if len(keys) > 1 {
				ui.Button("Replace").OnClick(func() { index.Set(i); pick(k) })
			}
			ui.Button("Remove").Tooltip("Remove " + k.String()).OnClick(func() { b.commit(m.change(id, slices.Delete(slices.Clone(keys), i, i+1), false)) })
		})
	}
	divider()
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			if len(keys) == 0 || index.Get() >= len(keys) {
				return "Add shortcut"
			}
			return "Replace " + keys[index.Get()].String()
		}).Style(s.FontWeight(s.Semibold), s.Grow(1))
		if len(keys) > 0 {
			ui.Button(func() string {
				if index.Get() == len(keys) {
					return "Replace first"
				}
				return "Add another"
			}).OnClick(func() {
				if index.Peek() == len(keys) {
					index.Set(0)
				} else {
					index.Set(len(keys))
				}
				reset.Set(false)
			})
		}
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		recordKey(first, "Record shortcut", false)
		ui.Text("then (optional)").Style(s.TextColor(s.Palette.TextMuted))
		recordKey(second, "Second key", true)
	})
	ui.TextInput(draft).Placeholder("Or type keys, e.g. Ctrl+K Ctrl+D").OnChange(func() { reset.Set(false) }).Label("Shortcut text").Style(s.Width(s.Fill), s.Font("monospace"))
	type candidate struct {
		value   string
		at      int
		restore bool
	}
	ui.DynamicOn(func() candidate { return candidate{draft.Get(), index.Get(), reset.Get()} }, func(d candidate) {
		var proposed []shortcut
		if d.restore {
			proposed = m.defaults[id]
		} else {
			if strings.TrimSpace(d.value) == "" {
				return
			}
			k, err := parseShortcut(d.value)
			if err != nil {
				ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger))
				return
			}
			proposed = slices.Clone(keys)
			if d.at >= len(keys) {
				proposed = append(proposed, k)
			} else {
				proposed[d.at] = k
			}
			for i, a := range proposed {
				for _, v := range proposed[i+1:] {
					if clashes(a, v) {
						caption("Already assigned to this command or used as its chord prefix.")
						return
					}
				}
			}
		}
		var warnings []string
		for _, k := range proposed {
			if cs := m.conflicts(id, k); len(cs) > 0 {
				warnings = append(warnings, k.String()+" is used by "+conflictNames(cs))
			}
		}
		label := "Save shortcut"
		if d.restore {
			label = "Restore default"
		}
		if len(warnings) > 0 {
			label = "Reassign"
			ui.Text(strings.Join(warnings, "\n")+"\nReassign removes the conflicting shortcut from its current owner.").Style(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.08)), s.Padding(10), s.Radius(6), s.Width(s.Fill))
		} else if slices.Equal(proposed, keys) {
			caption("Already assigned to this command.")
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			if d.restore {
				if len(proposed) == 0 {
					caption("Unbound")
				} else {
					keycap(proposed[0].String())
				}
			}
			spacer()
			ui.Button("Cancel").OnClick(func() { first.Set(ui.KeyShortcut{}); second.Set(ui.KeyShortcut{}); draft.Set(""); reset.Set(false) })
			ui.PrimaryButton(label).OnClick(func() { b.commit(m.change(id, proposed, d.restore)) })
		})
	})
	divider()
	refs := referenceKeys[id]
	if refs != [3]string{} {
		prefHeading("From other editors")
		for i, name := range []string{"Notepad++", "Sublime Text", "VS Code"} {
			if refs[i] == "" {
				continue
			}
			if k, err := parseShortcut(refs[i]); err == nil {
				b.suggestion(c, name, k, pick)
			}
		}
		caption("Windows defaults · Select a row to try it.")
	} else {
		prefHeading("Available shortcuts")
		count := 0
		for i := 1; i <= 12 && count < 3; i++ {
			k, err := parseShortcut(fmt.Sprintf("CmdOrCtrl+Shift+F%d", i))
			if err == nil && len(m.conflicts(id, k)) == 0 && !slices.Contains(keys, k) {
				b.suggestion(c, "Available", k, pick)
				count++
			}
		}
		caption("No matching reference shortcut. These keys are free in NotepadGo.")
	}
}

func (b *preferenceBrowser) suggestion(c commandInfo, name string, k shortcut, pick func(shortcut)) {
	cs := b.keys.conflicts(c.id, k)
	used := slices.Contains(b.keys.active[c.id], k)
	ui.ButtonBase().Label(name+" "+k.String()).Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(9, 12), s.Gap(5), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Accent))).OnClick(func() { pick(k) }).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(name).Style(s.Grow(1), s.FontWeight(s.Semibold))
			if used {
				caption("Current")
			} else if len(cs) == 0 {
				caption("Free")
			}
			keycap(k.String())
		})
		if len(cs) > 0 {
			ui.Text("Used by "+conflictNames(cs)).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		}
	})
}

// The stock recorder refuses shortcuts used by menu items before the app
// can offer Reassign. This focused button also accepts editor-only keys.
func recordKey(v *ui.Signal[ui.KeyShortcut], label string, allowTyping bool) {
	active := ui.NewSignal(false)
	button := ui.Button(func() string {
		if active.Get() {
			return "Press keys…"
		}
		if k := v.Get(); !k.IsZero() {
			return displayKey(k)
		}
		return label
	}).Label(label).Style(s.Grow(1), s.MinWidth(0), s.Dynamic(func() s.Attr {
		if active.Get() {
			return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
		}
		return s.Of()
	}))
	ui.Watch(button.Focused, func(on, _ bool) {
		if !on {
			active.Set(false)
		}
	})
	button.OnClick(func() { button.Focus(); active.Set(true) }).OnKey(func(e ui.KeyEvent) bool {
		if !active.Peek() {
			return false
		}
		if e.Key == ui.KeyUnknown {
			return true
		}
		active.Set(false)
		if e.Key == ui.KeyEscape && e.Mods == 0 {
			return true
		}
		k := ui.KeyShortcut{Key: e.Key, Mods: e.Mods}
		if allowTyping && e.Mods == 0 && e.Key == ui.KeyBackspace {
			k = ui.KeyShortcut{}
		}
		v.Set(k)
		return true
	})
}
