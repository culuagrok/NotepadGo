package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	art "notepad/assets"
)

// All symbols share a 24-unit view box. The button around each is at
// least twice that size and carries a spoken label.
var mobileIcons = map[string]string{
	"back":   "M15 5l-7 7 7 7",
	"more":   "M4 12h1m6 0h1m6 0h1",
	"trash":  "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7",
	"add":    "M12 4v16M4 12h16",
	"import": "M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5",
	"search": "M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0m-2 5 6 6",
	"note":   "M5 3h10l4 4v14H5zM9 11h6m-6 4h4",
	"paper":  "M6 3h14v18H6zM3 7h5m-5 5h5m-5 5h5m4-9h4m-4 4h4",
	"undo":   "M9 5 4 10l5 5M4 10h10a5 5 0 0 1 0 10h-2",
	"redo":   "M15 5l5 5-5 5m5-5H10a5 5 0 0 0 0 10h2",
	"up":     "M6 15l6-6 6 6", "down": "M6 9l6 6 6-6", "close": "M6 6l12 12M6 18 18 6",
	"pin":    "M8 3h8l-1 8 4 4H5l4-4zM12 15v6",
	"backup": "M3 6h18v4H3zM5 10v10h14V10M10 14h4",
	"folder": "M3 6h6l2 2h10v11H3z",
}

var mobileSymbols = map[string]*ui.SVG{}

func mobileIcon(name string) {
	if mobileSymbols[name] == nil {
		svg, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="` + mobileIcons[name] + `"/></svg>`))
		if err != nil {
			panic(err)
		}
		mobileSymbols[name] = svg
	}
	ui.Icon(mobileSymbols[name]).Style(s.Width(21), s.Height(21))
}

func mobileButton(icon, label string, action func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(s.Width(48), s.Height(48), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.Radius(14), s.TextColor(s.Palette.Accent), s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover))).
		OnClick(action).Children(func() { mobileIcon(icon) })
}

func mobileAction(icon, label string, action func()) ui.Element {
	c := ui.Current()
	return ui.ButtonBase().Label(label).Style(s.Direction(s.Horizontal), s.MinHeight(48), s.MinWidth(48), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(8, 10), s.Gap(6), s.Radius(14), s.TextColor(s.Palette.Accent), s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover))).
		OnClick(action).Children(func() {
		if icon != "" {
			mobileIcon(icon)
		}
		ui.Text(label).Style(s.FontWeight(s.Semibold)).Hidden(func() bool {
			if icon == "" {
				return false
			}
			scale := c.Preferences().TextScale
			return scale > 1.25 || icon != "add" && c.Size().Get().Width < 350
		})
	})
}

func mobileCompactAction(icon, label string, compact func() bool, action func()) ui.Element {
	c := ui.Current()
	return ui.ButtonBase().Label(label).Style(s.Direction(s.Horizontal), s.MinHeight(48), s.MinWidth(48), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(8, 10), s.Gap(6), s.Radius(14), s.TextColor(s.Palette.Accent), s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover))).
		OnClick(action).Children(func() {
		mobileIcon(icon)
		ui.Text(label).Style(s.FontWeight(s.Semibold)).Hidden(func() bool {
			return compact() || c.Preferences().TextScale > 1.25 || c.Size().Get().Width < 380
		})
	})
}

func mobileDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border), s.NoShrink(true))
}

func mobileBar(body func()) {
	mobileDivider()
	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Align(s.Center), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(body)
}

func (a *mobileApp) newButton() {
	mobileAction("add", "New note", a.create).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
}

func (a *mobileApp) view() {
	c := ui.Current()
	ui.Watch(c.Preferences, func(p, _ ui.Preferences) {
		p.Accent = s.Color{}
		light := ui.LightTheme().WithAccent(s.Hex("#23694d"))
		dark := ui.DarkTheme().WithAccent(s.Hex("#86d9ae"))
		light.FontSize, dark.FontSize = 16, 16
		c.SetThemes(light.WithPreferences(p), dark.WithPreferences(p))
	})
	a.after, a.post, a.toast = c.After, c.Post, c.Toast
	c.Post(a.receive)
	ui.Watch(a.picker.Get, func(busy, was bool) {
		if was && !busy {
			c.Post(a.receive)
		}
	})
	size := c.Size()
	wide := ui.NewMemo(func() bool { return size.Get().Width >= 720 && c.Preferences().TextScale <= 1.25 })
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.DynamicOn(a.loading.Get, func(state string) {
			if state != "" {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Padding(20)).Children(func() {
					ui.Text(state)
					if state != "Opening notes…" {
						mobileAction("", "Retry", a.load)
					}
				})
				return
			}
			ui.Shortcut(ui.Ctrl, ui.KeyN, a.create)
			ui.Show(a.failed, func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(4, 12), s.Align(s.Center), s.Background(s.Palette.Danger.Alpha(.1))).Children(func() {
					ui.Text("Couldn’t save on device").Role(ui.RoleStatus).Style(s.Grow(1))
					mobileAction("", "Retry", a.checkpoint)
				})
			})
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Key("library").Hidden(func() bool { return !wide.Get() && a.active.Get() != nil }).
					Style(s.Height(s.Fill), s.MinWidth(0), s.Dynamic(func() s.Attr {
						if wide.Get() && a.active.Get() != nil {
							return s.Width(280)
						}
						return s.Width(s.Fill)
					})).Children(func() {
					a.library(
						func() bool { return wide.Get() || a.active.Get() == nil },
						func() bool { return wide.Get() && a.active.Get() != nil },
					)
				})
				ui.Show(func() bool { return wide.Get() && a.active.Get() != nil }, func() {
					ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border))
				})
				ui.DynamicOn(a.active.Get, func(d *mobileNote) {
					if d == nil {
						return
					}
					ui.Column().Key("mobile-"+d.ID).Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(func() { a.document(d) })
				})
			})
		})
	})
}

func (a *mobileApp) library(visible, compact func() bool) {
	owl, _ := ui.DecodeBitmap(art.Icon)
	showTrash := a.trashSheet()
	showBackup := a.backupSheet()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(12, 12, 8, 18), s.Gap(10)).Children(func() {
		ui.Image(owl).Style(s.Width(36), s.Height(36), s.NoShrink(true))
		ui.Text("Notes").Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.FontSize(30), s.FontWeight(s.Bold))
		mobileButton("backup", "Backup & Restore", showBackup)
		mobileButton("trash", "Trash", showTrash)
	})
	ui.Row().Style(s.Width(s.Fill), s.Padding(4, 14), s.Align(s.Center)).Children(func() {
		ui.TextInput(a.search).Placeholder("Search notes").Label("Search notes").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(48), s.Radius(14), s.Padding(10, 14))
		ui.Show(func() bool { return a.search.Get() != "" }, func() {
			mobileButton("close", "Clear search", func() { a.search.Set("") })
		})
	})
	ui.ScrollView().Key("notes-list").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		// Keep the list and its scroll position while hidden. Defer
		// filtering and row construction until the library returns.
		var last uint64
		ui.DynamicOn(func() uint64 {
			if visible() {
				last = a.list.Get()
			}
			return last
		}, func(uint64) {
			ui.DynamicOn(a.search.Get, a.rows)
		})
	})
	mobileBar(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			mobileCompactAction("folder", "Open", compact, a.openDocument).Disabled(a.picker)
			mobileCompactAction("import", "Import", compact, a.importFile).Disabled(a.picker)
		})
		a.newButton()
	})
}

func (a *mobileApp) rows(query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	notes := slices.Clone(a.notes)
	slices.SortStableFunc(notes, func(x, y *mobileNote) int {
		if x.Pinned != y.Pinned {
			if x.Pinned {
				return -1
			}
			return 1
		}
		return y.Modified.Compare(x.Modified)
	})
	last := ""
	for _, d := range notes {
		if d.Trash {
			continue
		}
		title := d.title()
		snippet := ""
		for line := range strings.SplitSeq(d.Text, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && line != title && (q == "" || strings.Contains(strings.ToLower(line), q)) {
				snippet = mobileExcerpt(line)
				break
			}
		}
		if snippet == "" && !strings.Contains(strings.ToLower(title), q) {
			continue
		}
		group := "Recent"
		if d.Pinned {
			group = "Pinned"
		}
		if last != group {
			last = group
			ui.Row().Style(s.Padding(16, 18, 4, 18), s.Gap(6), s.Align(s.Center), s.TextColor(s.Palette.Accent)).Children(func() {
				if d.Pinned {
					mobileIcon("pin")
				}
				ui.Text(group).Style(s.FontWeight(s.Semibold))
			})
		}
		a.noteRow(d, title, cmp.Or(snippet, "On this device"))
	}
	if last == "" {
		msg := "Start your first note"
		if q != "" {
			msg = "No notes found"
		}
		ui.Column().Style(s.Padding(26), s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(msg).Style(s.FontWeight(s.Semibold), s.FontSize(19))
			if q == "" {
				ui.Text("Type a new note or import a text file.").Style(s.TextColor(s.Palette.TextMuted))
			}
		})
	}
}

func (a *mobileApp) noteRow(d *mobileNote, title, snippet string) {
	stamp := d.Modified.Format("Jan 2")
	if time.Since(d.Modified) < 24*time.Hour {
		stamp = d.Modified.Format("15:04")
	}
	glyph, tint := "note", s.Hex("#2f855a")
	if d.Paper {
		glyph, tint = "paper", s.Hex("#8954a6")
	} else if d.Pinned {
		tint = s.Hex("#b87318")
	}
	ui.ButtonBase().Key("note-"+d.ID).Label(title+", "+snippet).Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(74),
		s.Align(s.Center), s.Padding(12, 16), s.Gap(12), s.Background(func() s.Color {
			if a.active.Get() == d {
				return s.Palette.Accent.Alpha(.12)
			}
			return s.Transparent
		}), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed))).
		OnClick(func() { a.open(d) }).Children(func() {
		ui.Box().Style(s.Width(40), s.Height(46), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.Background(tint.Alpha(.16)), s.TextColor(tint)).Children(func() { mobileIcon(glyph) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), s.MaxLines(1))
				ui.Text(stamp).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Text(snippet).Style(s.MaxLines(1), s.TextColor(s.Palette.TextMuted))
		})
	})
}
