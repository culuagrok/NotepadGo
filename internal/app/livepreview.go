package app

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/account"
	"notepad/internal/task"
	"notepad/internal/subscription"
)

// The live preview (View > Markdown Preview, Ctrl+Shift+V) shows Markdown
// as it reads in the editor itself, as Obsidian does: off the lines with
// a caret its marks hide, headings show large, bullets as dots, tasks as
// check boxes that a click toggles, and tables, pictures and rules drawn
// in place of their source. The lines with a caret show their source to
// edit, and the file's text stays as it is.

// liveMarks is what the live preview draws over the text of an editor.
type liveMarks struct {
	repls  []editor.Replacement
	blocks []editor.Block
	styles []editor.LineStyle
	lines  []editor.LineBackground
	spans  []editor.TextBackground
}

// markdownSyntax is the Markdown the live preview reads: GitHub's, with
// footnotes and math, $x$ included.
const markdownSyntax = parser.Default | parser.ExtDollarMath

// headingScale is the size of a heading's text, by its level, as a
// multiple of the editor's.
var headingScale = [6]float32{1.75, 1.5, 1.3, 1.15, 1.05, 1}

var (
	codeFill   = s.Palette.Text.Alpha(0.06)
	quoteColor = s.Palette.TextMuted
	ruleLine   = s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	taskMark   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer))
)

// liveOn reports whether n shows its live preview: a Markdown file's, or
// an untitled document's, which then reads as Markdown.
func (n *note) liveOn() bool {
	return !n.paper && n.preview && (n.path == "" || isMarkdown(n.path))
}

// livePreview follows the text and the carets of n's editor with its
// live preview, or takes it away as it is turned off.
func (n *note) livePreview() {
	n.post = ui.Current().Post
	hover := newSubscriptionHover(n.code)
	ui.Effect(func() {
		n.ver.Get()
		on := n.liveOn()
		var size, width float32
		var look string
		if on {
			if n.width != nil {
				width = n.width.Get().Width
			}
			n.code.Version()
			n.code.Selections()
			assetsVer.Get()
			if n.ws != nil {
				n.ws.group().ver.Get()
				look = n.ws.codeLook()
			}
		}
		ui.Untrack(func() struct{} {
			if n.ws != nil {
				size = n.ws.textSize()
			}
			n.applyLive(on, size, look, width, hover)
			return struct{}{}
		})
	})
}

// applyLive gives n's editor the marks of its live preview, at the
// editor's text size and in the code colors of the look, its pictures as
// wide as the editor's width allows, or none.
func (n *note) applyLive(on bool, size float32, look string, width float32, hover *subscriptionHover) {
	var m liveMarks
	if on {
		if size <= 0 {
			size = 13
		}
		n.md.Theme = &markdown.Theme{FontSize: size, CodeColors: previewCode[look]}
		n.md.InlineMath = n.mathObject
		n.md.Extensions = markdownSyntax
		m = n.liveMarks(size, textWidth(width), hover)
	}
	if len(m.repls) == 0 && len(n.code.Replacements()) == 0 && len(m.blocks) == 0 && len(n.code.Blocks()) == 0 &&
		len(m.styles) == 0 && len(n.code.LineStyles()) == 0 && len(m.lines) == 0 && len(n.code.LineBackgrounds) == 0 &&
		len(m.spans) == 0 && len(n.code.TextBackgrounds) == 0 {
		return
	}
	n.code.SetReplacements(m.repls)
	n.code.SetBlocks(m.blocks)
	n.code.SetLineStyles(m.styles)
	n.code.LineBackgrounds = m.lines
	n.code.TextBackgrounds = m.spans
	n.code.Refresh()
}

// textWidth is the room the text has in an editor width wide, without
// its margins and scroll bar: 0, no limit, before it is laid out.
func textWidth(width float32) float32 {
	if width <= 0 {
		return 0
	}
	return max(width-40, 40)
}

// liveMarks works out the live preview of n's text, with headings
// scaled from size and pictures and diagrams fitting width (0 for no
// limit).
func (n *note) liveMarks(size, width float32, hover *subscriptionHover) liveMarks {
	b := n.code.Buffer
	src := b.String()
	if n.mdDoc == nil {
		n.mdDoc = parser.New(markdownSyntax)
	}
	n.mdDoc.Set(src)
	d := n.mdDoc
	carets := map[int]bool{}
	for _, sel := range n.code.Selections() {
		for l := b.Pos(sel.Start()).Line; l <= b.Pos(sel.End()).Line; l++ {
			carets[l] = true
		}
	}
	lineOf := func(off int) int { return b.Pos(off).Line }
	lineStart := func(l int) int { return b.Offset(editor.Pos{Line: l}) }
	// lastLine is the line of a block's last byte, its newline aside.
	lastLine := func(bl *parser.Block) int {
		end := bl.End
		if end > bl.Start && src[end-1] == '\n' {
			end--
		}
		return lineOf(end)
	}
	touched := func(first, last int) bool {
		for l := first; l <= last; l++ {
			if carets[l] {
				return true
			}
		}
		return false
	}
	var m liveMarks
	hide := func(start, end int) {
		if start < end && !carets[lineOf(start)] {
			m.repls = append(m.repls, editor.Replacement{Start: start, End: end})
		}
	}
	// inPlaceBlock shows what draw makes in place of lines first to last,
	// while no caret is on them; a click on non-interactive parts puts the
	// caret there. When ignoreInput is true, draw takes no input.
	inPlaceBlock := func(first, last int, height float32, label string, ignoreInput bool, draw func()) {
		if touched(first, last) {
			return
		}
		start := lineStart(first)
		end := len(src)
		if last+1 < b.LineCount() {
			end = lineStart(last + 1)
		}
		m.repls = append(m.repls, editor.Replacement{Start: start, End: end})
		m.blocks = append(m.blocks, editor.Block{Line: first, Height: height, Label: label, Interactive: true,
			Content: func(e ui.Element, _ editor.Block) {
				e.Children(func() {
					ui.Box().KeepFocus().Style(s.Width(s.Fill), s.Padding(4, 0), s.Cursor(s.CursorText)).
						OnClick(func() {
							n.code.Select(start, start)
							n.code.Refresh()
						}).
						Children(func() {
							box := ui.Box().Style(s.Width(s.Fill))
							if ignoreInput {
								// What it draws takes no press: a click goes to
								// the box, to edit.
								box.IgnoreInput(true)
							}
							box.Children(draw)
						})
				})
			}})
	}
	// inPlace shows what draw makes in place of lines first to last, but
	// while a caret is on them; a click on it puts the caret there.
	inPlace := func(first, last int, height float32, label string, draw func()) {
		inPlaceBlock(first, last, height, label, true, draw)
	}
	// inlineMath shows the formula x within text drawn, sized for text fsz
	// large on rows lh times as high, once it is, but while a caret is on
	// its line; until then, and when its TeX is wrong, its source shows.
	// A line with a formula taller than its rows, as a fraction, grows to
	// hold it (rowHeights).
	type formula struct {
		start, end int
		a          *asset
		fsz        float32
		line       int
	}
	var formulas []formula
	rowHeights := map[int]float32{} // line → height of its rows, × its font's size
	inlineMath := func(x *parser.Inline, fsz, lh float32) {
		line := lineOf(x.Start)
		if carets[line] || lineOf(max(x.Start, x.End-1)) != line || strings.TrimSpace(x.Text) == "" {
			return
		}
		a := mathAsset(x.Text, x.Display, fsz, n.post)
		if a == nil || a.err != nil {
			return
		}
		formulas = append(formulas, formula{x.Start, x.End, a, fsz, line})
		need := min(max(lh, (a.h+6)/fsz), maxMathRows)
		rowHeights[line] = max(rowHeights[line], need)
	}
	skip := -1 // blocks before it are drawn in place, as a table's cells
	version := b.Version()
	var subNow, peakNow, taskNow time.Time
	for i := 1; i < d.Len(); i++ {
		bl := d.Block(i)
		if i < skip {
			continue
		}
		first, last := lineOf(bl.Start), lastLine(bl)
		switch bl.Kind {
		case parser.Heading:
			m.styles = append(m.styles, editor.LineStyle{Line: first,
				Font: editor.Font{Size: size * headingScale[bl.Level-1], Weight: 700}, LineHeight: 1.4})
			if src[bl.Start] == '#' {
				j := bl.Start
				for j < bl.End && src[j] == '#' {
					j++
				}
				for j < bl.End && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				hide(bl.Start, j)
			} else if u := last + 1; u < b.LineCount() && isSetextLine(b.Line(u)) && !carets[u] {
				hide(lineStart(u), lineStart(u)+len(b.Line(u))) // its === or --- line
			}
			hs := size * headingScale[bl.Level-1]
			m.inlines(d, i, src, hide, func(x *parser.Inline) { inlineMath(x, hs, 1.4) })
		case parser.Paragraph:
			if pics := pictures(d.Inlines(i)); pics != nil {
				if !touched(first, last) {
					as := make([]*asset, len(pics))
					for k, p := range pics {
						as[k] = pictureAsset(n.path, p.Dest, n.post)
					}
					inPlace(first, last, assetHeight(as, width), "Picture", func() {
						ui.Column().Style(assetBox).Children(func() {
							for k, p := range pics {
								assetView(as[k], p.Text, p.Text, width)
							}
						})
					})
				}
				continue
			}
			m.inlines(d, i, src, hide, func(x *parser.Inline) { inlineMath(x, size, 1.5) })
		case parser.MathBlock:
			tex := strings.TrimSpace(d.Lines(i))
			if bl.Open || tex == "" || touched(first, last) {
				continue
			}
			f := mathAsset(tex, true, size, n.post)
			inPlace(first, last, assetHeight([]*asset{f}, width), "Formula", func() {
				ui.Column().Style(assetBox, s.Align(s.Center)).Children(func() {
					assetView(f, "Formula", "Formula", width)
				})
			})
		case parser.ThematicBreak:
			inPlace(first, last, 12, "Horizontal rule", func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(5, 0)).Children(func() { ui.Box().Style(ruleLine) })
			})
		case parser.HTMLBlock:
			if next := subscriptionTable(d, bl); next != nil {
				skip = next.Next
				tableLast := lastLine(next)
				if !touched(first, tableLast) {
					if subNow.IsZero() {
						subNow = ui.Current().Now().Local()
						watchSubscriptionDay(subNow, n.touchView)
					}
					rep := subscription.FromTable(d, bl.Next, subNow)
					// Table.End can stop before the closing pipe. Edit complete
					// lines so the delimiter stays with its row on add or delete.
					tableStart := lineStart(lineOf(next.Start))
					tableEnd := lineStart(tableLast) + len(b.Line(tableLast))
					onAction := func(action string, it subscription.Item) {
						n.subscriptionAction(tableStart, tableEnd, version, action, it)
					}
					rem := subscriptionReminders{
						lead: n.reminderLead,
						snoozeUntil: func(it subscription.Item) time.Time {
							return n.snoozeUntil(tableStart, it)
						},
					}
					fold := subscriptionFold{hidden: n.subSummaryHidden, toggle: func() {
						n.subSummaryHidden = !n.subSummaryHidden
						n.touchView()
						n.ws.touch()
					}}
					inPlaceBlock(first, tableLast, subscriptionHeight(rep, size, width, fold.hidden), "Subscriptions", false, func() {
						subscriptionViewWith(rep, size, width, onAction, rem, hover, fold)
					})
				}
			} else if next, warn := accountTable(d, bl); next != nil {
				skip = next.Next
				tableLast := lastLine(next)
				if !touched(first, tableLast) {
					if subNow.IsZero() {
						subNow = ui.Current().Now().Local()
						watchSubscriptionDay(subNow, n.touchView)
					}
					rep := account.FromTable(d, bl.Next, subNow)
					tableStart := lineStart(lineOf(next.Start))
					tableEnd := lineStart(tableLast) + len(b.Line(tableLast))
					onAction := func(action string, it account.Item) {
						n.accountAction(tableStart, tableEnd, version, action, it)
					}
					inPlaceBlock(first, tableLast, accountHeight(rep, size, width), "Accounts", false, func() {
						accountView(rep, warn, size, width, n.reminderLead(), onAction, hover)
					})
				}
			} else if next := taskTable(d, bl); next != nil {
				skip = next.Next
				tableLast := lastLine(next)
				if !touched(first, tableLast) {
					// Times left count minutes, so refresh on the minute.
					if taskNow.IsZero() {
						taskNow = ui.Current().Now().Local()
						delay := taskNow.Truncate(time.Minute).Add(time.Minute).Sub(taskNow)
						ui.OnCleanup(ui.Current().After(delay, n.touchView))
					}
					rep := task.FromTable(d, bl.Next, taskNow)
					tableStart := lineStart(lineOf(next.Start))
					tableEnd := lineStart(tableLast) + len(b.Line(tableLast))
					tr := taskTracker{now: taskNow, lead: n.reminderLead(), showDone: n.showDoneTasks, hover: hover,
						onAction: func(action string, it task.Item) {
							n.taskAction(tableStart, tableEnd, version, action, it)
						},
						toggle: func() {
							n.showDoneTasks = !n.showDoneTasks
							n.touchView()
							n.ws.touch()
						},
					}
					inPlaceBlock(first, tableLast, taskHeight(rep, size, tr.showDone), "Tasks", false, func() {
						taskView(rep, size, tr)
					})
				}
			}
		case parser.Table:
			skip = bl.Next
			text := src[bl.Start:bl.End]
			inPlace(first, last, float32(last-first)*size*2.2, "Table", func() { markdown.View(text, &n.md) })
		case parser.CodeBlock:
			if !bl.Fenced {
				continue
			}
			if strings.EqualFold(bl.Language(), "peak-hours") && !bl.Open && !touched(first, last) {
				if schedule, ok := parsePeakHours(d.Lines(i)); ok {
					// All schedules in this preview share a single minute timer.
					if peakNow.IsZero() {
						peakNow = ui.Current().Now().UTC()
						delay := peakNow.Truncate(time.Minute).Add(time.Minute).Sub(peakNow)
						ui.OnCleanup(ui.Current().After(delay, n.touchView))
					}
					label := "Peak hours"
					if schedule.title != "" {
						label = schedule.title + " peak hours"
					}
					inPlaceBlock(first, last, peakHoursHeight(size, n.peakDetails, schedule.title != ""), label, false, func() {
						peakHoursCard(schedule, peakNow, size, n.peakDetails, func() {
							n.peakDetails = !n.peakDetails
							n.touchView()
							n.ws.touch()
						})
					})
					continue
				}
			}
			if strings.EqualFold(bl.Language(), "mermaid") && !bl.Open {
				if !touched(first, last) {
					dg := diagramAsset(d.Lines(i), n.post)
					inPlace(first, last, assetHeight([]*asset{dg}, width), "Diagram", func() {
						ui.Column().Style(assetBox, s.Align(s.Center)).Children(func() {
							assetView(dg, "Mermaid diagram", "Mermaid", width)
						})
					})
				}
				continue
			}
			m.lines = append(m.lines, editor.LineBackground{First: first, Last: last, Color: codeFill})
			if !touched(first, last) {
				// The fences show as the code's language alone.
				open := lineStart(first)
				m.repls = append(m.repls, editor.Replacement{Start: open, End: open + len(b.Line(first)),
					Text: bl.Language(), Color: s.Palette.TextMuted})
				if last > first && isFence(b.Line(last)) {
					hide(lineStart(last), lineStart(last)+len(b.Line(last)))
				}
			}
		case parser.Quote:
			if d.Block(bl.Parent).Kind == parser.Quote {
				continue // its lines are its parent's
			}
			for l := first; l <= last; l++ {
				if carets[l] {
					continue
				}
				line, at := b.Line(l), lineStart(l)
				if l == first && bl.Alert != parser.NoAlert {
					// [!NOTE] shows as the alert's title.
					if j := strings.Index(line, "[!"); j >= 0 {
						if k := strings.IndexByte(line[j:], ']'); k > 0 {
							m.repls = append(m.repls, editor.Replacement{Start: at + j, End: at + j + k + 1,
								Text: bl.Alert.String(), Color: alertColor(bl.Alert)})
						}
					}
				}
				for j := 0; j < len(line) && (line[j] == ' ' || line[j] == '>'); j++ {
					if line[j] == '>' {
						m.repls = append(m.repls, editor.Replacement{Start: at + j, End: at + j + 1, Text: "▍", Color: quoteColor})
					}
				}
			}
		case parser.Item:
			if d.Block(bl.Parent).Ordered || carets[first] {
				continue
			}
			j := bl.Start + 1
			for j < bl.End && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if bl.Task != parser.NoTask && j+3 <= len(src) && src[j] == '[' && src[j+2] == ']' {
				m.repls = append(m.repls, n.taskBox(bl.Start, j+3, bl.Task == parser.Checked))
				continue
			}
			m.repls = append(m.repls, editor.Replacement{Start: bl.Start, End: bl.Start + 1, Text: "•"})
		}
	}
	for _, f := range formulas {
		m.repls = append(m.repls, n.mathReplacement(f.start, f.end, f.a, f.fsz, f.fsz*rowHeights[f.line]))
	}
	for line, lh := range rowHeights {
		k := slices.IndexFunc(m.styles, func(st editor.LineStyle) bool { return st.Line == line })
		switch {
		case k >= 0:
			m.styles[k].LineHeight = max(m.styles[k].LineHeight, lh)
		case lh > 1.5:
			m.styles = append(m.styles, editor.LineStyle{Line: line, LineHeight: lh})
		}
	}
	slices.SortFunc(m.repls, func(a, b editor.Replacement) int { return a.Start - b.Start })
	slices.SortFunc(m.styles, func(a, b editor.LineStyle) int { return a.Line - b.Line })
	return m
}

// maxMathRows is how high, as a multiple of the text's size, the rows of
// a line grow to hold a formula: a taller one shrinks to fit.
const maxMathRows = 3.5

// inlines hides the marks of the inlines of block i: those around
// emphasis, code and the text of links, and fills code with a color;
// math gives its formulas.
func (m *liveMarks) inlines(d *parser.Document, i int, src string, hide func(start, end int), math func(x *parser.Inline)) {
	in := d.Inlines(i)
	for k := range in {
		x := &in[k]
		switch x.Kind {
		case parser.Strong, parser.Emphasis, parser.Strikethrough:
			w := 1
			switch {
			case x.Kind == parser.Strong:
				w = 2
			case x.Kind == parser.Strikethrough && strings.HasPrefix(src[x.Start:x.End], "~~"):
				w = 2
			}
			if x.End-x.Start > 2*w {
				hide(x.Start, x.Start+w)
				hide(x.End-w, x.End)
			}
		case parser.Math:
			math(x)
		case parser.Code:
			w := 0
			for x.Start+w < x.End && src[x.Start+w] == '`' {
				w++
			}
			if x.End-x.Start > 2*w {
				hide(x.Start, x.Start+w)
				hide(x.End-w, x.End)
				m.spans = append(m.spans, editor.TextBackground{Start: x.Start, End: x.End, Color: codeFill})
			}
		case parser.Text:
			// The backslashes of escapes, as \*.
			t := src[x.Start:x.End]
			for j := 0; j+1 < len(t); j++ {
				if t[j] == '\\' && strings.IndexByte(asciiPunct, t[j+1]) >= 0 {
					hide(x.Start+j, x.Start+j+1)
					j++
				}
			}
		case parser.Link:
			if x.Auto {
				if src[x.Start] == '<' && src[x.End-1] == '>' {
					hide(x.Start, x.Start+1)
					hide(x.End-1, x.End)
				}
				continue
			}
			if x.Next == k+1 || src[x.Start] != '[' {
				continue
			}
			end := x.Start + 1
			for _, c := range in[k+1 : x.Next] {
				end = max(end, c.End)
			}
			if end < x.End && src[end] == ']' {
				hide(x.Start, x.Start+1)
				hide(end, x.End)
			}
		}
	}
}

// asciiPunct are the characters a backslash escapes.
const asciiPunct = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// pictures returns the pictures of inlines that are pictures alone, which
// show in place of their source, their Text their description; else nil.
func pictures(in []parser.Inline) []parser.Inline {
	var out []parser.Inline
	for k := 0; k < len(in); k = in[k].Next {
		switch in[k].Kind {
		case parser.Image:
			p := in[k]
			p.Text = parser.PlainText(in[k+1 : in[k].Next])
			out = append(out, p)
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(in[k].Text) != "" {
				return nil
			}
		default:
			return nil
		}
	}
	return out
}

// alertColor is the color of an alert's title, as GitHub's.
func alertColor(a parser.Alert) s.Color {
	switch a {
	case parser.AlertTip:
		return s.Palette.Success
	case parser.AlertWarning:
		return s.Palette.Warning
	case parser.AlertCaution:
		return s.Palette.Danger
	}
	return s.Palette.Accent
}

// isSetextLine reports whether line is the === or --- under a heading.
func isSetextLine(line string) bool {
	t := strings.TrimSpace(line)
	return t != "" && (strings.Trim(t, "=") == "" || strings.Trim(t, "-") == "")
}

// isFence reports whether line is a code fence.
func isFence(line string) bool {
	t := strings.TrimLeft(line, " ")
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

// subscriptionMarker is the standalone HTML comment that marks the
// Markdown table following it as a subscription tracker.
const subscriptionMarker = "<!-- subscriptions -->"

// subscriptionTable returns the top-level Markdown table following a
// standalone subscription marker HTML block bl after optional blank
// lines, or nil.
func subscriptionTable(d *parser.Document, bl *parser.Block) *parser.Block {
	if bl.Parent != 0 || bl.Next >= d.Len() {
		return nil
	}
	src := d.Source()
	if strings.TrimSpace(src[bl.Start:bl.End]) != subscriptionMarker {
		return nil
	}
	next := d.Block(bl.Next)
	if next.Kind != parser.Table || next.Parent != 0 || strings.TrimSpace(src[bl.End:next.Start]) != "" {
		return nil
	}
	return next
}

// taskBox draws a check box in place of a task's "- [ ]", which a click
// toggles in the text, the editor keeping the keyboard.
func (n *note) taskBox(start, end int, done bool) editor.Replacement {
	label, mark := "Not done", "☐"
	if done {
		label, mark = "Done", "☑"
	}
	return editor.Replacement{Start: start, End: end, Label: label, Interactive: true,
		Content: func(e ui.Element, r editor.Replacement) {
			e.Children(func() {
				ui.Box().KeepFocus().Style(taskMark).Role(ui.RoleCheckBox).Label(label).OnClick(func() {
					text := "x"
					if done {
						text = " "
					}
					n.code.Buffer.Edit(editor.Edit{Start: r.End - 2, End: r.End - 1, Text: text})
				}).Children(func() { ui.Text(mark) })
			})
		}}
}

// mathReplacement shows the formula a, drawn for text fsz large, in
// place of its source from start to end, on its line's baseline: one
// taller than the line, rowH, shrinks to fit it.
func (n *note) mathReplacement(start, end int, a *asset, fsz, rowH float32) editor.Replacement {
	img, _ := a.img.(*ui.SVG)
	w, h, depth := a.w, a.h, a.depth
	if h > rowH {
		k := rowH / h
		w, h, depth = w*k, h*k, depth*k
	}
	fm := ui.Font{Family: n.code.Font.Family, Size: fsz}.Metrics()
	base := (rowH + fm.Ascent - fm.Descent) / 2
	top := min(max(base-(h-depth), 0), rowH-h)
	return editor.Replacement{Start: start, End: end, Width: w + 2, Label: "Formula",
		Content: func(e ui.Element, _ editor.Replacement) {
			e.Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 0, 0, 1)).Children(func() {
					ui.Image(img).Label("Formula").Style(s.Width(w), s.Height(h), s.Shrink(0), s.TextColor(s.Palette.Text))
				})
			})
		}}
}

// mathObject draws the formula tex within the text of a table, size
// DIPs large, once it is drawn: until then, and when its TeX is wrong,
// its source shows.
func (n *note) mathObject(tex string, size float32) (markdown.InlineObject, bool) {
	a := mathAsset(tex, false, size, n.post)
	img, ok := (*ui.SVG)(nil), false
	if a != nil && a.err == nil {
		img, ok = a.img.(*ui.SVG)
	}
	if !ok {
		return markdown.InlineObject{}, false
	}
	return markdown.InlineObject{Width: a.w, Height: a.h - a.depth, Depth: a.depth,
		Draw: func(p *ui.Painter, r ui.Rect) { p.Icon(img, r, s.Palette.Text) }}, true
}
