package app

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"
)

// look is a choice of View > Theme: MyGo's light or dark theme, or one of
// the app's own, with the native appearance (title bar, menus, dialogs)
// that goes with it.
type look struct {
	id, label string
	source    mygo.ThemeSource
	// theme makes the window's theme; nil is MyGo's for the appearance.
	theme func() *ui.Theme
	// code colors code, in the editor and the Markdown preview: nil is
	// GitHub's colors, as MyGo has them.
	code tokenColors
}

// tokenColors are the colors of kinds of tokens, in hex.
type tokenColors map[syntax.TokenKind]string

// looks are the themes of View > Theme, in groups split by separators:
// those that follow the system, the light ones and the dark ones.
var looks = [][]look{
	{
		{"system", "System", mygo.ThemeSystem, nil, nil},
		{"light", "Light", mygo.ThemeLight, nil, nil},
		{"dark", "Dark", mygo.ThemeDark, nil, nil},
	},
	{
		{"paper", "Paper", mygo.ThemeLight, paperTheme, paperCode},
		{"mint", "Mint", mygo.ThemeLight, mintTheme, nil},
	},
	{
		{"gray", "Gray", mygo.ThemeDark, grayTheme, nil},
		{"midnight", "Midnight", mygo.ThemeDark, midnightTheme, nil},
		{"coffee", "Coffee", mygo.ThemeDark, coffeeTheme, coffeeCode},
	},
}

// lookByID returns the look id names, and false for none.
func lookByID(id string) (look, bool) {
	for _, g := range looks {
		for _, l := range g {
			if l.id == id {
				return l, true
			}
		}
	}
	return look{}, false
}

// lookID is the look chosen, which every window follows.
var lookID = ui.NewSignal("system")

// windowLook is what a window's theme is made from: the look chosen,
// the color of a sticky note, and the desktop's settings.
type windowLook struct {
	id, color string
	prefs     ui.Preferences
}

// followLook has the window show the look chosen, or, while the workspace
// it shows is a sticky note, the color of that.
func followLook(front func() *workspace) {
	c := ui.Current()
	ui.Watch(func() windowLook {
		w := front()
		if w == nil {
			return windowLook{lookID.Get(), "", c.Preferences()}
		}
		w.ver.Get()
		return windowLook{lookID.Get(), w.noteColorOf(), c.Preferences()}
	}, func(l, _ windowLook) {
		c.SetTheme(windowTheme(l.id, l.color, l.prefs))
	})
}

// windowTheme returns the theme of the look id, or of the note color
// when not "", following the desktop's text size and contrast but keeping
// its own accent; nil, MyGo's own themes, for System, Light and Dark.
func windowTheme(id, color string, p ui.Preferences) *ui.Theme {
	p.Accent = style.Color{}
	if nc, ok := noteColorByID(color); ok && nc.theme != nil {
		return nc.theme().WithPreferences(p)
	}
	l, ok := lookByID(id)
	if !ok || l.theme == nil {
		return nil
	}
	return l.theme().WithPreferences(p)
}

// paperTheme is warm, yellowed paper with brown ink, as the page of an old
// book: easy on the eyes for long reading.
func paperTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#f4ecd8")
	t.Surface = style.Hex("#ebe1c8")
	t.SurfaceHover = style.Hex("#e2d6b9")
	t.SurfacePressed = style.Hex("#d8caa9")
	t.Border = style.Hex("#d3c39f")
	t.Text = style.Hex("#433422")
	t.TextMuted = style.Hex("#6f5c44")
	t.InactiveAccent = style.Hex("#9c8b70")
	t.Scrollbar = style.RGBA(67, 52, 34, 0.32)
	return t.WithAccent(style.Hex("#a0522d"))
}

// mintTheme is a soft green, light but not white.
func mintTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#eef6f0")
	t.Surface = style.Hex("#e0ede4")
	t.SurfaceHover = style.Hex("#d3e5d9")
	t.SurfacePressed = style.Hex("#c6dccd")
	t.Border = style.Hex("#c0d6c7")
	t.Text = style.Hex("#1f3a2b")
	t.TextMuted = style.Hex("#4f6d5c")
	t.InactiveAccent = style.Hex("#7d978a")
	t.Scrollbar = style.RGBA(31, 58, 43, 0.3)
	return t.WithAccent(style.Hex("#2f855a"))
}

// grayTheme is neutral gray on dark gray, softer than Dark's near black.
func grayTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#2b2b2b")
	t.Surface = style.Hex("#333333")
	t.SurfaceHover = style.Hex("#3d3d3d")
	t.SurfacePressed = style.Hex("#474747")
	t.Border = style.Hex("#494949")
	t.Text = style.Hex("#d4d4d4")
	t.TextMuted = style.Hex("#999999")
	t.InactiveAccent = style.Hex("#6e6e6e")
	return t.WithAccent(style.Hex("#8a9bb0"))
}

// midnightTheme is pale blue-gray text on deep navy.
func midnightTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#0f172a")
	t.Surface = style.Hex("#1a2438")
	t.SurfaceHover = style.Hex("#243049")
	t.SurfacePressed = style.Hex("#2e3b56")
	t.Border = style.Hex("#2f3d55")
	t.Text = style.Hex("#e2e8f0")
	t.TextMuted = style.Hex("#94a3b8")
	t.InactiveAccent = style.Hex("#64748b")
	return t.WithAccent(style.Hex("#38bdf8"))
}

// coffeeTheme is Paper by night: cream text on dark brown.
func coffeeTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#2a241d")
	t.Surface = style.Hex("#342c23")
	t.SurfaceHover = style.Hex("#3e352a")
	t.SurfacePressed = style.Hex("#483e31")
	t.Border = style.Hex("#4b4033")
	t.Text = style.Hex("#e8dcc4")
	t.TextMuted = style.Hex("#a8987d")
	t.InactiveAccent = style.Hex("#7d705c")
	t.Scrollbar = style.RGBA(232, 220, 196, 0.3)
	return t.WithAccent(style.Hex("#d9a55b"))
}

// paperCode colors code as ink on old paper: rust, ochre, olive and
// slate in place of GitHub's bright blue and red.
var paperCode = tokenColors{
	syntax.TokenKeyword:   "#9c3d10",
	syntax.TokenOperator:  "#9c3d10",
	syntax.TokenType:      "#8a5a00",
	syntax.TokenFunction:  "#74418a",
	syntax.TokenMeta:      "#74418a",
	syntax.TokenProperty:  "#2f5d74",
	syntax.TokenConstant:  "#2f5d74",
	syntax.TokenNumber:    "#2f5d74",
	syntax.TokenAttribute: "#2f5d74",
	syntax.TokenEscape:    "#2f5d74",
	syntax.TokenString:    "#4a6619",
	syntax.TokenRegexp:    "#4a6619",
	syntax.TokenTag:       "#2d6a4f",
	syntax.TokenComment:   "#857356",
	syntax.TokenHeading:   "#7a3410",
	syntax.TokenLink:      "#2f5d74",
	syntax.TokenCode:      "#4a6619",
	syntax.TokenInserted:  "#3f6b1f",
	syntax.TokenDeleted:   "#9b2c2c",
	syntax.TokenInvalid:   "#b42318",
}

// coffeeCode is paperCode by night.
var coffeeCode = tokenColors{
	syntax.TokenKeyword:   "#e08a5f",
	syntax.TokenOperator:  "#e08a5f",
	syntax.TokenType:      "#e5b567",
	syntax.TokenFunction:  "#c9a0dc",
	syntax.TokenMeta:      "#c9a0dc",
	syntax.TokenProperty:  "#9fc5b0",
	syntax.TokenConstant:  "#9fc5b0",
	syntax.TokenNumber:    "#9fc5b0",
	syntax.TokenAttribute: "#9fc5b0",
	syntax.TokenEscape:    "#9fc5b0",
	syntax.TokenString:    "#b8c77a",
	syntax.TokenRegexp:    "#b8c77a",
	syntax.TokenTag:       "#a9c97a",
	syntax.TokenComment:   "#948670",
	syntax.TokenHeading:   "#e5b567",
	syntax.TokenLink:      "#9fc5b0",
	syntax.TokenCode:      "#b8c77a",
	syntax.TokenInserted:  "#a9c97a",
	syntax.TokenDeleted:   "#e88a7a",
	syntax.TokenInvalid:   "#ff6b5b",
}

// codeThemes and previewCode are the editor's and the preview's colors of
// code of each look with colors of its own, made once: an editor colors
// itself anew when given another theme.
var codeThemes, previewCode = func() (map[string]*editor.Theme, map[string]*markdown.CodeColors) {
	ed, md := map[string]*editor.Theme{}, map[string]*markdown.CodeColors{}
	for _, g := range looks {
		for _, l := range g {
			if l.code == nil {
				continue
			}
			ct, cc := &editor.Theme{}, &markdown.CodeColors{Text: style.Palette.Text}
			for k, hex := range l.code {
				ct.Tokens[k].Color = style.Hex(hex)
				cc.Tokens[k].Color = style.Hex(hex)
			}
			// As MyGo's own colors have them, which a theme of the app's
			// replaces with its colors.
			for _, k := range []syntax.TokenKind{syntax.TokenHeading, syntax.TokenStrong} {
				ct.Tokens[k].Bold, cc.Tokens[k].Bold = true, true
			}
			ct.Tokens[syntax.TokenEmphasis].Italic, cc.Tokens[syntax.TokenEmphasis].Italic = true, true
			ed[l.id], md[l.id] = ct, cc
		}
	}
	return ed, md
}()

// themeFile is where the chosen look is kept, in PathUserData.
func themeFile() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "theme.txt")
}

func loadTheme() string {
	if f := themeFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			if l, ok := lookByID(strings.TrimSpace(string(b))); ok {
				return l.id
			}
		}
	}
	return "system"
}

func saveTheme(id string) {
	if f := themeFile(); f != "" {
		if err := os.WriteFile(f, []byte(id), 0o644); err != nil {
			log.Println("saving theme:", err)
		}
	}
}

// applyTheme shows the look id in every window, with its native
// appearance.
func applyTheme(id string) {
	l, ok := lookByID(id)
	if !ok {
		return
	}
	mygo.Theme.SetSource(l.source)
	lookID.Set(l.id)
}

// setTheme applies a look to every window, checks its menu item and
// remembers it for the next launch. The groups of the menu are radio
// groups of their own, so the items of the others are unchecked here.
func setTheme(id string) {
	showTheme(id)
	if notepad != nil && notepad.prefs != nil {
		notepad.touch()
	} else {
		saveTheme(id)
	}
}
func showTheme(id string) {
	applyTheme(id)
	for _, g := range looks {
		for _, l := range g {
			check("theme-"+l.id, l.id == id)
		}
	}
}

// themeMenu is View > Theme, with current checked.
func themeMenu(current string) (items []*mygo.MenuItem) {
	for i, g := range looks {
		if i > 0 {
			items = append(items, mygo.Separator())
		}
		for _, l := range g {
			items = append(items, &mygo.MenuItem{
				ID: "theme-" + l.id, Label: l.label, Type: mygo.MenuItemRadio, Checked: l.id == current,
				Click: func(*mygo.MenuItem, *mygo.Window) { setTheme(l.id) },
			})
		}
	}
	return items
}
