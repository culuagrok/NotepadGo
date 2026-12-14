package app

import (
	"log"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// noteColor is a color a sticky note can have, as paper notes come in.
type noteColor struct {
	id, label string
	// swatch is the color shown in the menu: the note's background.
	swatch string
	// theme makes the note's theme; nil follows View > Theme.
	theme func() *ui.Theme
}

// noteColors are the colors of a sticky note: the theme's, then pastel
// paper and a dark one.
var noteColors = []noteColor{
	{"", "Theme", "", nil},
	{"yellow", "Yellow", "#fff7c2", paperNote("#fff7c2", "#fbeb8f", "#3d3510", "#62561f", "#9a7400")},
	{"green", "Green", "#e3f7d4", paperNote("#e3f7d4", "#c9edb1", "#1f3a17", "#46633a", "#3f8f2a")},
	{"pink", "Pink", "#ffe0ec", paperNote("#ffe0ec", "#ffc4da", "#4a1f2e", "#734353", "#c2386e")},
	{"purple", "Purple", "#ece3ff", paperNote("#ece3ff", "#d9c9ff", "#2e2150", "#574a7a", "#7048c8")},
	{"blue", "Blue", "#ddefff", paperNote("#ddefff", "#bfdfff", "#13304d", "#3d5a77", "#2a6fc0")},
	{"orange", "Orange", "#ffe8d1", paperNote("#ffe8d1", "#ffd2a8", "#4a2b10", "#724e2f", "#c8661b")},
	{"charcoal", "Charcoal", "#2f2f33", darkNote("#2f2f33", "#3b3b40", "#ececec", "#a8a8ad", "#f2c94c")},
}

// noteColorByID returns the color id names, and false for none.
func noteColorByID(id string) (noteColor, bool) {
	for _, c := range noteColors {
		if c.id == id {
			return c, true
		}
	}
	return noteColor{}, false
}

// paperNote returns the theme of a note of light paper: its background
// bg, its bar, its text and muted text, and the accent of its caret and
// selection.
func paperNote(bg, bar, text, muted, accent string) func() *ui.Theme {
	return func() *ui.Theme { return noteTheme(ui.LightTheme(), bg, bar, text, muted, accent) }
}

// darkNote is paperNote for a dark note.
func darkNote(bg, bar, text, muted, accent string) func() *ui.Theme {
	return func() *ui.Theme { return noteTheme(ui.DarkTheme(), bg, bar, text, muted, accent) }
}

func noteTheme(t *ui.Theme, bg, bar, text, muted, accent string) *ui.Theme {
	ink := s.Hex(text)
	t.Background = s.Hex(bg)
	t.Surface = s.Hex(bar)
	t.SurfaceHover = t.Surface.Mix(ink, 0.08)
	t.SurfacePressed = t.Surface.Mix(ink, 0.14)
	t.Border = t.Surface.Mix(ink, 0.15)
	t.Text = ink
	t.TextMuted = s.Hex(muted)
	t.InactiveAccent = t.TextMuted
	t.Scrollbar = ink.Alpha(0.3)
	return t.WithAccent(s.Hex(accent))
}

// setColor gives the sticky note of w the color id.
func (w *workspace) setColor(id string) {
	if _, ok := noteColorByID(id); !ok || w.color == id {
		return
	}
	w.color = id
	w.touch()
	w.redraw()
}

// noteColorOf returns the color the window of w shows: its own while it
// is a sticky note, else "", the theme's.
func (w *workspace) noteColorOf() string {
	if w == nil || !w.sticky {
		return ""
	}
	return w.color
}

// codeLook returns the look whose colors of code the editors of w show:
// the theme's, or none of its own, GitHub's, on a colored note.
func (w *workspace) codeLook() string {
	if w.noteColorOf() != "" {
		return ""
	}
	return lookID.Get()
}

// swatchIcons are the swatches of the color menu, by color, made the
// first time it opens; nil where one could not be made.
var swatchIcons = sync.OnceValue(func() map[string]*mygo.MenuIcon {
	icons := map[string]*mygo.MenuIcon{}
	for _, c := range noteColors {
		fill := `<circle cx="8" cy="8" r="6" fill="` + c.swatch + `" stroke="#000" stroke-opacity="0.3"/>`
		if c.swatch == "" { // the theme's: half light, half dark
			fill = `<path d="M8 2a6 6 0 0 0 0 12Z" fill="#ffffff"/><path d="M8 2a6 6 0 0 1 0 12Z" fill="#3b3b40"/><circle cx="8" cy="8" r="6" fill="none" stroke="#000" stroke-opacity="0.3"/>`
		}
		svg, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">` + fill + `</svg>`))
		if err == nil {
			icons[c.id], err = mygo.NewMenuIconSVG(svg, false)
		}
		if err != nil {
			log.Println("note color:", err)
		}
	}
	return icons
})

// colorMenu fills m with the colors of the note of w, its own checked.
func (w *workspace) colorMenu(m *ui.Menu) {
	m.Item("Preferences…").OnClick(func() { w.openPreferences(false) })
	m.Item("Background…").OnClick(func() {
		if n := w.active(); n != nil {
			n.showSettings()
		}
	})
	m.Separator()
	icons := swatchIcons()
	for _, c := range noteColors {
		it := m.Item(c.label).Radio(w.color == c.id).OnClick(func() { w.setColor(c.id) })
		if ic := icons[c.id]; ic != nil {
			it.Icon(ic)
		}
	}
}
