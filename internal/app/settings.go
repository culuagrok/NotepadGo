package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// A single definition feeds the inspector, JSON validation and reset.
type setting struct {
	key, label, category, hint string
	initial                    any
	choices                    []string
	min, max                   float64
	fractional                 bool
	read                       func() any
	apply                      func(any)
}

type values map[string]any

func (s setting) validate(v any) error {
	switch s.initial.(type) {
	case string:
		x, ok := v.(string)
		if !ok {
			return fmt.Errorf("expected text")
		}
		if len(s.choices) > 0 && !slices.Contains(s.choices, x) {
			return fmt.Errorf("choose %s", strings.Join(s.choices, ", "))
		}
		if strings.HasSuffix(s.key, "LineColor") && x != "" && x != "auto" {
			if _, err := style.ParseHex(x); err != nil {
				return fmt.Errorf("use auto, a hex color like #80808018, or leave it blank")
			}
		}
		if strings.HasSuffix(s.key, ".ink") || strings.HasSuffix(s.key, ".sheet") {
			if _, err := style.ParseHex(x); err != nil {
				return fmt.Errorf("use a hex color like #254792")
			}
		}
	case bool:
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("expected true or false")
		}
	case float64:
		x, ok := v.(float64)
		if !ok || x < s.min || x > s.max || !s.fractional && x != float64(int(x)) {
			return fmt.Errorf("expected a number from %g to %g", s.min, s.max)
		}
	}
	return nil
}

func (g *group) definitions() []setting {
	var list []setting
	category := "General"
	add := func(key, label, hint string, initial any, choices ...string) *setting {
		list = append(list, setting{key: key, label: label, category: category, hint: hint, initial: initial, choices: choices})
		return &list[len(list)-1]
	}
	number := func(key, label, hint string, d, lo, hi float64) *setting {
		s := add(key, label, hint, d)
		s.min, s.max = lo, hi
		return s
	}
	str := func(key, label, hint string, ptr *string, d string, choices ...string) {
		s := add(key, label, hint, d, choices...)
		s.read = func() any { return *ptr }
		s.apply = func(v any) { *ptr = v.(string) }
	}
	integer := func(key, label, hint string, ptr *int, d, lo, hi int) {
		s := number(key, label, hint, float64(d), float64(lo), float64(hi))
		s.read = func() any { return float64(*ptr) }
		s.apply = func(v any) { *ptr = int(v.(float64)) }
	}
	var themes, patterns []string
	for _, ls := range looks {
		for _, l := range ls {
			themes = append(themes, l.id)
		}
	}
	for _, p := range paperPatterns {
		patterns = append(patterns, p.id)
	}
	s := add("appearance.theme", "Color theme", "System follows your desktop appearance.", "system", themes...)
	s.read = func() any { return lookID.Peek() }
	s.apply = func(v any) {
		id := v.(string)
		if id != lookID.Peek() {
			showTheme(id)
		}
	}
	add(reminderSetting, "Reminders", "Desktop alerts from all open Markdown trackers: subscription renewals, trial endings and expiring accounts the chosen days before and on the date, and tasks at their due time. Requires NotepadGo to be running.", "off", "off", "1 day", "3 days", "7 days")
	s = add("files.newNoteMode", "New note mode", "Choose how new tabs and sticky notes open.", "plain", "plain", "markdown", "paper")
	s.read = func() any {
		if g.newMode == "" {
			return "plain"
		}
		return g.newMode
	}
	s.apply = func(v any) {
		g.newMode = v.(string)
		if g.newMode == "plain" {
			g.newMode = ""
		}
	}
	s = add("editor.wordWrap", "Word wrap", "Markdown wraps only Markdown files. Paper, live preview and sticky notes always wrap.", "markdown", "markdown", "on", "off")
	s.read = func() any {
		if g.wrap == nil {
			return "markdown"
		}
		if *g.wrap {
			return "on"
		}
		return "off"
	}
	s.apply = func(v any) {
		g.wrap = nil
		if v != "markdown" {
			on := v == "on"
			g.wrap = &on
		}
	}
	s = add("outline.visible", "Show outline", "Display headings beside Markdown documents.", true)
	s.read = func() any { return g.outlineOn() }
	s.apply = func(v any) { on := v.(bool); g.outline = &on }
	s = number("outline.width", "Outline width", "Width in logical pixels.", outlineWidth, outlineMinWidth, outlineMaxWidth)
	s.fractional = true
	s.read = func() any { return float64(g.outlineWidth.Peek()) }
	s.apply = func(v any) { g.outlineWidth.Set(float32(v.(float64))) }
	category = "Files"
	str("files.openFoldersIn", "Open folders in", "Automatic reuses an empty workspace, or adds one to the window if you have a folder, files or unsaved notes. New window gives each folder its own window. An already open folder always comes to the front.", &g.openFoldersIn, folderAutomatic, folderAutomatic, folderNew, folderCurrent)
	category = "Editor"
	number("editor.tabSize", "Tab size", "Use 0 for the language default. Explicit sizes also apply to tab conversion.", 0, 0, 32)
	add("editor.indent", "Indentation", "Choose how to indent new lines.", "auto", "auto", "spaces", "tabs", "detect")
	add("editor.lineNumbers", "Line numbers", "Hidden in Paper Mode, preview and sticky notes.", "on", "on", "relative", "off")
	add("editor.whitespace", "Show whitespace", "Display marks for spaces and tabs.", "selection", "selection", "none", "all", "trailing", "boundary")
	add("editor.cursor", "Cursor shape", "Choose the shape of each text caret.", "bar", "bar", "block", "underline")
	number("editor.wrapColumn", "Wrap column", "Use 0 to wrap at the window edge.", 0, 0, 1000)
	add("editor.wrapIndent", "Wrapped line indentation", "Align wrapped lines with their source or add a level.", "same", "same", "none", "deeper")
	add("editor.autoClose", "Auto-close brackets", "Insert matching brackets and quotes as you type.", true)
	add("editor.indentGuides", "Indent guides", "Draw a vertical guide at each indentation level.", true)
	add("editor.activeLine", "Highlight active line", "Highlight lines containing a caret.", true)
	s = add("editor.lineStripes", "Alternate line colors", "Tint odd and even lines differently to make rows easier to follow. Not shown in Paper Mode.", false)
	s.read = func() any { return g.lineStripes }
	s.apply = func(v any) { g.lineStripes = v.(bool) }
	str("editor.oddLineColor", "Odd line color", "Fill of lines 1, 3, 5… with alternate line colors: auto for a light tint of the accent color, a hex color such as #80808018 (the last two digits are opacity), or blank for none.", &g.oddLineColor, "")
	str("editor.evenLineColor", "Even line color", "Fill of lines 2, 4, 6… with alternate line colors: auto for a light tint of the accent color, a hex color such as #80808018 (the last two digits are opacity), or blank for none.", &g.evenLineColor, "auto")
	add("editor.folding", "Code folding", "Show controls to collapse sections of code.", true)
	add("editor.scrollPastEnd", "Scroll past end", "Allow scrolling below the final line.", true)
	number("editor.scrollMargin", "Scroll margin", "Lines to keep around the cursor. Use 0 for the default or −1 for none.", 0, -1, 100)
	add("editor.multiCursor", "Add cursor modifier", "Hold while clicking to add a caret. Add Shift to select a column.", "alt", "alt", "primary")
	for _, a := range []struct {
		prefix, name string
		ap           *editorAppearance
	}{{"editor", "Normal windows", &g.normal}, {"sticky", "Sticky notes", &g.sticky}} {
		category = a.name
		str(a.prefix+".fontFamily", "Font family", "Enter an installed family name or leave blank for the system monospace font.", &a.ap.FontFamily, "")
		s = number(a.prefix+".fontSize", "Font size", "Zoom level in logical pixels.", defaultTextSize, minTextSize, maxTextSize)
		s.fractional = true
		s.read = func() any {
			if a.ap.FontSize == 0 {
				return float64(defaultTextSize)
			}
			return float64(a.ap.FontSize)
		}
		s.apply = func(v any) {
			a.ap.FontSize = float32(v.(float64))
			if a.ap.FontSize == defaultTextSize {
				a.ap.FontSize = 0
			}
		}
		category = "Paper · " + a.name
		k := a.prefix + ".paper."
		p, d := &a.ap.Paper, defaultPaper()
		str(k+"pattern", "Paper pattern", "Choose the ruling for Paper Mode.", &p.Pattern, d.Pattern, patterns...)
		str(k+"sheet", "Paper color", "Hex color of the sheet.", &p.Sheet, d.Sheet)
		str(k+"ink", "Ink color", "Hex color of handwritten text.", &p.Ink, d.Ink)
		str(k+"font", "Handwriting font", "Use an installed family, Patrick Hand or Dancing Script.", &p.Font, d.Font)
		integer(k+"size", "Handwriting size", "Size at 100% zoom.", &p.Size, d.Size, 12, 40)
		integer(k+"spacing", "Line spacing", "Percentage of handwriting size.", &p.Spacing, d.Spacing, 125, 220)
		integer(k+"strength", "Line strength", "Opacity of the ruling in percent.", &p.Strength, d.Strength, 10, 100)
		s = add(k+"margin", "Red margin", "Draw a red margin on the sheet.", d.Margin)
		s.read = func() any { return p.Margin }
		s.apply = func(v any) { p.Margin = v.(bool) }
	}
	for _, a := range []struct {
		name  string
		group backgroundGroup
	}{{"normal", normalGroup}, {"sticky", stickyGroup}, {"paper", paperGroup}} {
		category = "Background · " + a.name
		k := "background." + a.name + "."
		slot := g.backgrounds.slot(a.group)
		// The group default is optional. Per-document overrides remain in the session.
		get := func() background {
			if *slot != nil {
				return **slot
			}
			return background{Scale: 100, Opacity: 25, TileScale: 100}
		}
		for _, f := range []struct {
			name, label string
			initial     any
			lo, hi      float64
			options     []string
			read        func(background) any
			set         func(*background, any)
		}{
			{"path", "Image path", "", 0, 0, nil, func(b background) any { return b.Path }, func(b *background, v any) { b.Path = v.(string) }},
			{"scale", "Image size (%)", float64(100), 10, 250, nil, func(b background) any { return float64(b.Scale) }, func(b *background, v any) { b.Scale = int(v.(float64)) }},
			{"opacity", "Opacity (%)", float64(25), 5, 100, nil, func(b background) any { return float64(b.Opacity) }, func(b *background, v any) { b.Opacity = int(v.(float64)) }},
			{"placement", "Placement", "", 0, 0, []string{"", topLeft, topRight, bottomLeft, bottomRight}, func(b background) any { return b.Placement }, func(b *background, v any) { b.Placement = v.(string) }},
			{"repeat", "Repeat pattern", "", 0, 0, []string{"", originalTiles, pageTiles}, func(b background) any { return b.Repeat }, func(b *background, v any) { b.Repeat = v.(string) }},
			{"tileScale", "Tile size (%)", float64(100), 10, 400, nil, func(b background) any {
				if b.TileScale == 0 {
					return float64(100)
				}
				return float64(b.TileScale)
			}, func(b *background, v any) { b.TileScale = int(v.(float64)) }},
			{"x", "Horizontal offset", float64(0), -.5, .5, nil, func(b background) any { return float64(b.X) }, func(b *background, v any) { b.X = float32(v.(float64)) }},
			{"y", "Vertical offset", float64(0), -.5, .5, nil, func(b background) any { return float64(b.Y) }, func(b *background, v any) { b.Y = float32(v.(float64)) }},
		} {
			s := add(k+f.name, f.label, "Default for "+string(a.group)+". Individual note overrides take priority.", f.initial, f.options...)
			s.min, s.max, s.fractional = f.lo, f.hi, f.lo < 0
			s.read = func() any { return f.read(get()) }
			s.apply = func(v any) { b := get(); f.set(&b, v); *slot = &b }
		}
	}
	return list
}

func (v values) editorOptions(st *editor.State) {
	st.TabSize = int(v["editor.tabSize"].(float64))
	st.Indent = editor.IndentStyle(slices.Index([]string{"auto", "spaces", "tabs", "detect"}, v["editor.indent"].(string)))
	st.LineNumbers = editor.LineNumbers(slices.Index([]string{"on", "relative", "off"}, v["editor.lineNumbers"].(string)))
	st.Whitespace = editor.Whitespace(slices.Index([]string{"selection", "none", "all", "trailing", "boundary"}, v["editor.whitespace"].(string)))
	st.CursorShape = editor.CursorShape(slices.Index([]string{"bar", "block", "underline"}, v["editor.cursor"].(string)))
	st.WrapColumn = int(v["editor.wrapColumn"].(float64))
	st.WrapIndent = editor.WrapIndent(slices.Index([]string{"same", "none", "deeper"}, v["editor.wrapIndent"].(string)))
	st.NoAutoClose = v["editor.autoClose"] == false
	st.NoActiveLine = v["editor.activeLine"] == false
	st.NoIndentGuides = v["editor.indentGuides"] == false
	st.NoFolding = v["editor.folding"] == false
	st.NoScrollPastEnd = v["editor.scrollPastEnd"] == false
	st.ScrollMargin = int(v["editor.scrollMargin"].(float64))
	st.MultiCursorModifier = 0
	if v["editor.multiCursor"] == "primary" {
		st.MultiCursorModifier = ui.Cmd
	}
}
