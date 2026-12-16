package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// The outline, as Obsidian and VS Code show one: beside a Markdown
// document, at the right of the window, the list of its headings,
// indented by level, the one the caret is under marked. A click on one
// scrolls its line to the top of the editor and puts the caret there. View
// > Outline (Ctrl+Shift+O), or the × of the panel, shows or hides it in
// every window. Dragging the line at its left edge makes it wider or
// narrower in every window, and a double click on it puts it back; the
// session keeps the choice and the width. Sticky notes show none.

// outlineWidth is how wide the outline is at first, and the bounds of its
// width and of the editor's beside it.
const (
	outlineWidth    = 240
	outlineMinWidth = 140
	outlineMaxWidth = 640
	editorMinWidth  = 240
)

// heading is a heading of a document, as the outline lists it.
type heading struct {
	level int    // 1 to 6
	title string // its text, without its marks
	line  int    // the line it starts on, from 0
}

// outlineOn reports whether View > Outline is on, as it is until it is
// first turned off.
func (g *group) outlineOn() bool { return g.outline == nil || *g.outline }

// toggleOutline shows the outline in every window, or hides it.
func (w *workspace) toggleOutline() {
	g := w.group()
	on := !g.outlineOn()
	g.outline = &on
	syncMenus(w.active())
	g.touch()
	g.redraw()
}

// hasOutline reports whether n shows an outline: a Markdown document's,
// or an untitled one's read as Markdown, in a window with tabs.
func (n *note) hasOutline() bool {
	if n.ws == nil {
		return false
	}
	n.ws.ver.Get()
	n.ws.group().ver.Get()
	n.ver.Get()
	return !n.paper && !n.ws.sticky && n.ws.group().outlineOn() && (isMarkdown(n.path) || n.path == "" && n.preview)
}

// docView makes n's editor and, at its right, its outline when it has
// one, the line between them dragged to resize it.
func (n *note) docView() {
	editorPane := func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(n.body)
	}
	if n.ws != nil && n.ws.group().prefs != nil {
		p := n.ws.group().prefs
		if i := p.fileIndex(n.path); i >= 0 {
			p.jsonView(i, editorPane)
			return
		}
	}
	ui.DynamicOn(n.hasOutline, func(on bool) {
		if !on {
			editorPane()
			return
		}
		g := n.ws.group()
		ui.Split(g.outlineWidth, editorPane, n.outlineView).Second().Reset(outlineWidth).
			Limits(ui.SplitLimits{FirstMin: editorMinWidth, SecondMin: outlineMinWidth, SecondMax: outlineMaxWidth}).
			Style(s.Width(s.Fill), s.Height(s.Fill))
		ui.Watch(g.outlineWidth.Get, func(float32, float32) { g.touch() })
	})
}

// headings returns the headings of src, in order.
func headings(d *parser.Document, src string) []heading {
	d.Set(src)
	return headingsFrom(d, buildLineIndex(src, lineIndex{}))
}

func headingsFrom(d *parser.Document, li lineIndex) []heading {
	var hs []heading
	lc := lineCursor{li: li}
	for i := 1; i < d.Len(); i++ {
		bl := d.Block(i)
		if bl.Kind != parser.Heading {
			continue
		}
		hs = append(hs, heading{level: bl.Level, title: headingTitle(d.Inlines(i)), line: lc.lineOf(bl.Start)})
	}
	return hs
}

// headingTitle is the text of a heading's inlines, without their marks.
func headingTitle(inl []parser.Inline) string {
	var b strings.Builder
	for _, in := range inl {
		switch in.Kind {
		case parser.Text, parser.Code, parser.Math, parser.Mention, parser.Reference:
			b.WriteString(in.Text)
		case parser.SoftBreak, parser.LineBreak:
			b.WriteByte(' ')
		}
	}
	return strings.TrimSpace(b.String())
}

// current returns the index of the heading whose section holds line, -1
// for none: the last one at or above it.
func current(hs []heading, line int) int {
	i, _ := slices.BinarySearchFunc(hs, line+1, func(h heading, l int) int { return h.line - l })
	return i - 1
}

// jumpTo scrolls the line of h to the top of n's editor and puts the
// caret at its start.
func (n *note) jumpTo(h heading) {
	n.code.GoTo(editor.Pos{Line: h.line})
	n.code.ScrollTo(h.line)
	n.code.Refresh()
}

// outlineView makes the outline of n: a title, the headings, or a word
// that there are none.
func (n *note) outlineView() {
	t := ui.Untrack(ui.Current().Theme)
	bufVer := ui.NewMemo(func() uint64 { return n.code.Version() })
	hs := ui.NewMemoFunc(func() []heading {
		bufVer.Get()
		d, _, li := n.parsedMarkdown()
		return headingsFrom(d, li)
	}, slices.Equal)
	curLine := ui.NewMemo(func() int {
		list := hs.Get()
		head := n.code.Selection().Head
		var line int
		if n.mdDoc != nil && n.mdBuf == n.code.Buffer && n.mdDocVer == bufVer.Get() {
			line = n.mdLines.lineOf(head)
		} else {
			line = n.code.Buffer.Pos(head).Line
		}
		i := current(list, line)
		if i < 0 {
			return -1
		}
		return list[i].line
	})
	top := ui.NewMemo(func() int {
		m := 6
		for _, h := range hs.Get() {
			m = min(m, h.level)
		}
		return m
	})
	ui.Column().Key("outline").Label("Outline").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Padding(t.Space(1.5), t.Space(1), t.Space(1), t.Space(3))).Children(func() {
				ui.Text("OUTLINE").Style(s.Grow(1), s.FontSize(t.FontSize-3), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.ButtonBase().Key("outline-close").Label("Hide outline").Tooltip(n.ws.keyTip("Hide outline", "view.outline")).KeepFocus().
					Style(s.Width(t.Space(5)), s.Height(t.Space(5)), s.Align(s.Center), s.Justify(s.Center), s.Radius(t.Radius-2),
						s.Hover(s.Background(s.Palette.SurfaceHover))).
					Children(func() {
						ui.Text("×").Style(s.FontSize(t.FontSize-1), s.TextColor(s.Palette.TextMuted))
					}).
					OnClick(func() { n.ws.toggleOutline() })
			})
			ui.Show(func() bool { return len(hs.Get()) == 0 }, func() {
				ui.Text("No headings").Style(s.Padding(t.Space(1), t.Space(3)), s.FontSize(t.FontSize-1), s.TextColor(s.Palette.TextMuted))
			})
			ui.ScrollView().Key("outline-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(0, t.Space(1), t.Space(2))).Children(func() {
					ui.For(hs, func(h heading) heading { return h }, func(h heading) {
						on := func() bool { return curLine.Get() == h.line }
						ui.ButtonBase().Label(h.title).Tooltip(h.title).KeepFocus().
							Style(s.Width(s.Fill), s.Radius(t.Radius-2), s.Direction(s.Horizontal), s.Justify(s.Start), s.Align(s.Center),
								s.Padding(t.Space(1), t.Space(2), t.Space(1), t.Space(2)+float32(h.level-top.Peek())*t.Space(3)),
								s.Background(func() s.Color {
									if on() {
										return s.Palette.Accent.Alpha(0.14)
									}
									return s.Transparent
								}),
								s.Hover(s.Background(s.Palette.SurfaceHover))).
							Children(func() {
								weight := s.Weight(400)
								if h.level == top.Peek() {
									weight = s.Semibold
								}
								ui.Text(h.title).Style(s.SingleLine(true), s.Ellipsis("…"), s.FontSize(t.FontSize-1), s.FontWeight(weight),
									s.TextColor(func() s.Color {
										if on() {
											return s.Palette.Text
										}
										return s.Palette.TextMuted
									}))
							}).
							OnClick(func() { n.jumpTo(h) })
					})
				})
			})
		})
}
