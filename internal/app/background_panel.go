package app

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func backgroundValue[T comparable](n *note, read func(background) T) *ui.Signal[T] {
	v := ui.NewSignal(read(n.background()))
	ui.Watch(func() T { return read(n.trackedBackground()) }, func(x, _ T) { v.Set(x) })
	return v
}

func (n *note) backgroundControls(k backgroundGroup) {
	g := n.ws.group()
	ui.DynamicOn(func() string { return n.trackedBackground().Path }, func(path string) {
		if path == "" {
			ui.Button("Add background…").KeepFocus().Style(s.Width(s.Fill)).OnClick(n.chooseBackground)
			if k != paperGroup {
				ui.Text("Choose a PNG, JPEG, GIF or SVG for this note.").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			}
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			paperHeading("Image")
			ui.Text(filepath.Base(path)).Tooltip(path).Style(s.FontSize(12), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		})
		ui.Show(func() bool { g.ver.Get(); return g.picture(path).err != nil }, func() {
			ui.Text("Image unavailable. Choose another file.").Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Button("Change…").KeepFocus().Style(s.Grow(1)).OnClick(n.chooseBackground)
			ui.Button("Move").Tooltip("Drag the image on the page").KeepFocus().Style(s.Grow(1)).
				Disabled(func() bool { g.ver.Get(); return g.picture(path).bitmap == nil || n.trackedBackground().Repeat != "" }).
				OnClick(func() {
					n.settingsOpen, n.movingBackground = false, true
					n.touchView()
				})
			ui.Button("Remove").Tooltip("Remove from this note").KeepFocus().Style(s.Grow(1)).OnClick(func() {
				n.setBackground(background{})
			})
		})
		repeat := backgroundValue(n, func(b background) bool { return b.Repeat != "" })
		ui.Checkbox(repeat, "Repeat pattern").OnChange(func() {
			b := n.background()
			b.Repeat = ""
			if repeat.Peek() {
				b.Repeat = originalTiles
			}
			n.setBackground(b)
		})
		ui.Show(repeat, func() {
			basis := backgroundValue(n, func(b background) string { return b.Repeat })
			backgroundSelect("Based on", basis, []string{originalTiles, pageTiles}, func(choice string) {
				b := n.background()
				b.Repeat = choice
				if choice == pageTiles {
					b.TileScale = 35
				} else {
					b.TileScale = 100
				}
				n.setBackground(b)
			})
			n.backgroundSlider("Tile size", 10, 400, func(b *background) *int { return &b.TileScale })
		}, func() {
			position := backgroundValue(n, func(b background) string {
				if b.Placement != "" {
					return b.Placement
				}
				if b.X != 0 || b.Y != 0 {
					return "Custom"
				}
				return "Center"
			})
			backgroundSelect("Placement", position, []string{"Center", topLeft, topRight, bottomLeft, bottomRight}, func(choice string) {
				b := n.background()
				b.Placement, b.X, b.Y = choice, 0, 0
				n.setBackground(b)
			})
			n.backgroundSlider("Image size", 10, 250, func(b *background) *int { return &b.Scale })
		})
		n.backgroundSlider("Opacity", 5, 100, func(v *background) *int { return &v.Opacity })
	})
	ui.Show(func() bool {
		n.trackedBackground()
		return *n.backgrounds.slot(k) != nil
	}, func() {
		ui.Text(func() string {
			if n.trackedBackground().Path == "" {
				return "Hidden on this note"
			}
			return "This note only"
		}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Button(func() string {
			if n.trackedBackground().Path == "" {
				return "Remove from all " + string(k)
			}
			return "Apply to all " + string(k)
		}).Style(s.Width(s.Fill)).KeepFocus().
			Tooltip("Replace all backgrounds in this group, including individual choices").OnClick(n.applyGroupBackground)
		ui.Show(func() bool { g.ver.Get(); return *g.backgrounds.slot(k) != nil }, func() {
			ui.Button("Use group background").Style(s.Width(s.Fill)).KeepFocus().OnClick(n.useGroupBackground)
		})
	}, func() {
		ui.Show(func() bool { g.ver.Get(); return *g.backgrounds.slot(k) != nil }, func() {
			ui.Text("Using group background").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func backgroundSelect(title string, value *ui.Signal[string], options []string, set func(string)) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Box().Style(s.Width(82)).Children(func() { paperHeading(title) })
		ui.Select(value, options).Label("Background "+strings.ToLower(title)).
			Style(s.Grow(1), s.MinWidth(0)).OnChange(func() { set(value.Peek()) })
	})
}

func (n *note) backgroundSlider(title string, lo, hi float64, field func(*background) *int) {
	value := backgroundValue(n, func(b background) float64 { return float64(*field(&b)) })
	settingsSlider("Background", title, lo, hi, 5, "%", value, func(x int) {
		b := n.background()
		*field(&b) = x
		n.setBackground(b)
	})
}

// Start a free drag at the actual pinned position.
func (b background) free(size ui.Size, img *ui.Bitmap) background {
	if b.Placement == "" || img == nil || size.Width <= 0 || size.Height <= 0 {
		return b
	}
	box := b.box(ui.Rect{W: size.Width, H: size.Height}, img)
	b.X = (box.X+box.W/2)/size.Width - .5
	b.Y = (box.Y+box.H/2)/size.Height - .5
	b.Placement = ""
	return b
}

// Use the whole page while positioning, even when the settings panel
// would cover it on a narrow sticky note.
func (n *note) moveBackgroundView() {
	g := n.ws.group()
	layer := ui.Box().Label("Move background").Focusable().AutoFocus().
		Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0),
			s.Cursor(s.CursorGrab), s.Pressed(s.Cursor(s.CursorGrabbing)))
	size := layer.Size()
	var start ui.Point
	var initial background
	layer.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		b := n.background()
		switch ev.Kind {
		case ui.PointerPress:
			start = ui.Point{X: ev.X, Y: ev.Y}
			initial = b.free(size.Get(), g.picture(b.Path).bitmap)
		case ui.PointerMove, ui.PointerRelease:
			r := size.Get()
			if r.Width > 0 && r.Height > 0 && b.Path == initial.Path {
				b.Placement = ""
				b.X = initial.X + (ev.X-start.X)/r.Width
				b.Y = initial.Y + (ev.Y-start.Y)/r.Height
				n.setBackground(b)
			}
		}
	})
	move := func(key ui.Key) bool {
		r := size.Get()
		b := n.background()
		b = b.free(r, g.picture(b.Path).bitmap)
		switch key {
		case ui.KeyEscape, ui.KeyEnter:
			n.showSettings()
			return true
		case ui.KeyLeft:
			b.X -= 1 / max(1, r.Width)
		case ui.KeyRight:
			b.X += 1 / max(1, r.Width)
		case ui.KeyUp:
			b.Y -= 1 / max(1, r.Height)
		case ui.KeyDown:
			b.Y += 1 / max(1, r.Height)
		default:
			return false
		}
		n.setBackground(b)
		return true
	}
	layer.OnKey(func(ev ui.KeyEvent) bool {
		if g.prefs == nil {
			return ev.Mods == 0 && move(ev.Key)
		}
		return n.ws.route("background", ui.KeyShortcut{Key: ev.Key, Mods: ev.Mods}, func(id string) bool {
			switch id {
			case "background.done":
				return move(ui.KeyEscape)
			case "background.up":
				return move(ui.KeyUp)
			case "background.down":
				return move(ui.KeyDown)
			case "background.left":
				return move(ui.KeyLeft)
			case "background.right":
				return move(ui.KeyRight)
			}
			return false
		})
	})
	win := ui.Current().Size()
	layer.Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(10), s.Right(10), s.Padding(6), s.Radius(8),
			s.Background(s.Palette.Surface), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return win.Get().Width > 360 }, func() {
				ui.Text("Drag or use arrow keys").Style(s.FontSize(12), s.Padding(0, 6))
			})
			ui.Button("Center").KeepFocus().OnClick(func() {
				b := n.background()
				b.X, b.Y, b.Placement = 0, 0, ""
				n.setBackground(b)
			})
			ui.PrimaryButton("Done").OnClick(n.showSettings)
		})
	})
}
