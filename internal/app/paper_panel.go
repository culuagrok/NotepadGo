package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type paperSwatch struct{ name, hex string }

var sheets = []paperSwatch{
	{"White", "#ffffff"}, {"Ivory", "#fffdf5"}, {"Wheat", "#fbefd5"},
	{"Mint", "#edf8f0"}, {"Sky", "#edf6ff"}, {"Blush", "#fff1f2"}, {"Lilac", "#f4effc"},
}
var inks = []paperSwatch{
	{"Blue", "#254792"}, {"Black", "#242735"}, {"Purple", "#65369b"},
	{"Red", "#b53242"}, {"Teal", "#096661"}, {"Sepia", "#81472f"},
}

// Bind the controls to the shared stationery. Changes in another window
// and Reset update the controls without firing their input handlers.
func paperValue[T comparable](w *workspace, read func(paperStyle) T) *ui.Signal[T] {
	v := ui.NewSignal(read(w.appearance().Paper))
	ui.Watch(func() T { return read(w.trackedAppearance().Paper) }, func(x, _ T) { v.Set(x) })
	return v
}

func (n *note) showSettings() {
	n.movingBackground, n.settingsOpen = false, true
	n.touchView()
}

func (n *note) settingsPanel(k backgroundGroup) {
	w := n.ws
	win := ui.Current().Size()
	title, label := "Background", "background settings"
	if k == paperGroup {
		title, label = "Paper Mode", "paper settings"
	}
	closePanel := func() { n.settingsOpen = false; n.touchView() }
	panel := ui.Column().Key("settings-panel").Label(title).
		Style(s.Width(276), s.MaxWidth(s.Percent(100)), s.Height(s.Fill), s.NoShrink(true),
			s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border),
			s.Dynamic(func() s.Attr {
				if win.Get().Width < 570 {
					return s.Of(s.Position(s.Absolute), s.Right(0), s.Top(0))
				}
				return s.Of()
			}))
	if w.group().prefs != nil {
		panel.OnKey(func(e ui.KeyEvent) bool {
			return w.route("panel", ui.KeyShortcut{Key: e.Key, Mods: e.Mods}, func(id string) bool {
				if id != "panel.close" {
					return false
				}
				closePanel()
				return true
			})
		})
	} else {
		panel.OnShortcut(0, ui.KeyEscape, closePanel)
	}
	panel.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Padding(10, 14)).Children(func() {
			ui.Box().Style(s.Width(17), s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, s.Palette.Accent, 3)
				p.Fill(ui.Rect{X: r.X + 3, Y: r.Y, W: 1, H: r.H}, s.Palette.AccentText.Alpha(0.6), 0)
				for i := range 2 {
					p.Fill(ui.Rect{X: r.X + 7, Y: r.Y + 6 + float32(i*4), W: 7, H: 1}, s.Palette.AccentText, 0)
				}
			})
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.FontSize(15), s.Grow(1))
			ui.ButtonBase().Label("Close "+label).Tooltip("Close settings").KeepFocus().
				Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(5), s.Hover(s.Background(s.Palette.SurfaceHover))).
				Children(func() { ui.Text("×").Style(s.FontSize(19), s.TextColor(s.Palette.TextMuted)) }).
				OnClick(closePanel)
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(9), s.Padding(0, 15, 14)).Children(func() {
				if k == paperGroup {
					w.paperSample()
				}
				n.backgroundControls(k)
				if k != paperGroup {
					return
				}
				w.patternPicker()
				w.paperColors("Paper", sheets, false)
				w.paperColors("Ink", inks, true)
				w.paperFonts()
				w.paperSlider("Font size", 12, 40, 1, "", func(v *paperStyle) *int { return &v.Size })
				w.paperSlider("Line spacing", 125, 220, 5, "%", func(v *paperStyle) *int { return &v.Spacing })
				w.paperSlider("Line strength", 10, 100, 5, "%", func(v *paperStyle) *int { return &v.Strength })
				margin := paperValue(w, func(v paperStyle) bool { return v.Margin })
				ui.Checkbox(margin, "Red margin").OnChange(func() { v := w.appearance().Paper; v.Margin = margin.Peek(); w.setPaperStyle(v) })
			})
		})
		if k != paperGroup {
			return
		}
		ui.Row().Style(s.Gap(8), s.Padding(10, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Button("Reset").Tooltip("Reset paper settings").KeepFocus().OnClick(func() { w.setPaperStyle(defaultPaper()); n.useGroupBackground() })
			ui.Box().Style(s.Grow(1))
			ui.Button("Exit Paper Mode").KeepFocus().OnClick(func() { n.setPaper(false, false) })
		})
	})
}

func (w *workspace) paperSample() {
	sample := ui.Box().Style(s.Width(s.Fill), s.Height(59), s.Radius(7), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	var glyphs []ui.Glyph
	var shapedFamily string
	var shaped bool
	ui.Effect(func() {
		a := w.trackedAppearance()
		family := a.Paper.Font
		if family == "" {
			family = a.FontFamily
		}
		if !shaped || family != shapedFamily {
			glyphs = ui.Shape("Nét chữ, nết người", ui.Font{Family: family, Size: 22})
			shapedFamily, shaped = family, true
		}
		sample.Repaint()
	})
	sample.Draw(func(p *ui.Painter, r ui.Rect) {
		v := w.appearance().Paper
		v.draw(p, r, 34, 39, 20, backgroundPicture{})
		p.Glyphs(glyphs, r.X+30, r.Y+38, s.Hex(v.Ink))
	})
}

func paperHeading(title string) {
	ui.Text(title).Style(s.FontWeight(s.Medium), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}

func (w *workspace) patternPicker() {
	sheet := ui.NewMemo(func() string { return w.trackedAppearance().Paper.Sheet })
	swatches := make([]ui.Element, 0, len(paperPatterns))
	ui.Column().Style(s.Gap(6)).Children(func() {
		for i := 0; i < len(paperPatterns); i += 3 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, pat := range paperPatterns[i : i+3] {
					ui.ButtonBase().Label(pat.label).KeepFocus().
						Style(s.Direction(s.Vertical), s.Width(0), s.Grow(1), s.Height(54), s.Gap(3), s.Padding(4), s.Radius(6), s.Align(s.Center),
							s.BorderWidth(1.5), s.BorderColor(func() s.Color {
								if w.trackedAppearance().Paper.Pattern == pat.id {
									return s.Palette.Accent
								}
								return s.Palette.Border
							}), s.Background(func() s.Color {
								if w.trackedAppearance().Paper.Pattern == pat.id {
									return s.Palette.Accent.Alpha(0.08)
								}
								return s.Transparent
							}), s.Hover(s.Background(s.Palette.SurfaceHover))).
						Children(func() {
							swatch := ui.Box().Style(s.Width(s.Fill), s.Height(22), s.Radius(3), s.Overflow(s.Clip)).
								Draw(func(p *ui.Painter, r ui.Rect) {
									v := w.appearance().Paper
									v.Pattern = pat.id
									v.Strength = 65
									v.Margin = false
									step := float32(16)
									if pat.id == "ruled" || pat.id == "dashed" {
										step = 7
									}
									v.draw(p, r, step, 4, 5, backgroundPicture{})
								})
							swatches = append(swatches, swatch)
							ui.Text(pat.label).Style(s.FontSize(12), s.SingleLine(true))
						}).OnClick(func() { v := w.appearance().Paper; v.Pattern = pat.id; w.setPaperStyle(v) })
				}
			})
		}
	})
	ui.Effect(func() {
		sheet.Get()
		for _, sw := range swatches {
			sw.Repaint()
		}
	})
}

func (w *workspace) paperColors(title string, colors []paperSwatch, ink bool) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Grow(1)).Children(func() { paperHeading(title) })
		for _, c := range colors {
			name := c.name + " " + strings.ToLower(title)
			ui.ButtonBase().Label(name).Tooltip(name).KeepFocus().
				Style(s.Width(23), s.Height(23), s.Radius(12), s.BorderWidth(1.5), s.Padding(2),
					s.BorderColor(func() s.Color {
						v := w.trackedAppearance().Paper
						if ink && v.Ink == c.hex || !ink && v.Sheet == c.hex {
							return s.Palette.Accent
						}
						return s.Transparent
					}), s.Hover(s.BorderColor(s.Palette.TextMuted))).
				Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(10), s.Background(s.Hex(c.hex)), s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.12)))
				}).OnClick(func() {
				v := w.appearance().Paper
				if ink {
					v.Ink = c.hex
				} else {
					v.Sheet = c.hex
				}
				w.setPaperStyle(v)
			})
		}
		if ink {
			color := paperValue(w, func(v paperStyle) s.Color { return s.Hex(v.Ink) })
			ui.ColorWell(color).Label("Custom ink").Tooltip("Custom ink color").Style(s.Padding(2)).OnChange(func() {
				c := color.Peek()
				v := w.appearance().Paper
				v.Ink = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
				w.setPaperStyle(v)
			})
		}
	})
}

func (w *workspace) paperFonts() {
	more := w.fontPalette("Paper font")
	ui.Column().Style(s.Gap(5)).Children(func() {
		paperHeading("Handwriting")
		ui.Row().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			const follow = "Editor font"
			current := paperValue(w, func(v paperStyle) string {
				if v.Font == "" {
					return follow
				}
				return v.Font
			})
			ui.Select(current, []string{"Patrick Hand", "Dancing Script", follow}).Label("Handwriting font").Style(s.Grow(1), s.MinWidth(0)).OnChange(func() {
				name := current.Peek()
				if name == follow {
					name = ""
				}
				w.setPaperFont(name)
			})
			ui.Button("…").Label("Browse paper fonts").Tooltip("All installed fonts").OnClick(func() { more.Open.Set(true) })
		})
	})
}

func (w *workspace) paperSlider(title string, lo, hi, step float64, unit string, field func(*paperStyle) *int) {
	value := paperValue(w, func(v paperStyle) float64 { return float64(*field(&v)) })
	settingsSlider("Paper", title, lo, hi, step, unit, value, func(x int) {
		v := w.appearance().Paper
		*field(&v) = x
		w.setPaperStyle(v)
	})
}

func settingsSlider(section, title string, lo, hi, step float64, unit string, value *ui.Signal[float64], set func(int)) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Box().Style(s.Width(82)).Children(func() { paperHeading(title) })
		ui.StepSlider(value, lo, hi, step).Label(section+" "+strings.ToLower(title)).Style(s.Grow(1), s.MinWidth(20)).OnChange(func() {
			set(int(value.Peek()))
		})
		ui.Text(func() string { return fmt.Sprintf("%.0f%s", value.Get(), unit) }).Style(s.Width(36), s.FontSize(12), s.FontFeatures("tnum"))
	})
}
