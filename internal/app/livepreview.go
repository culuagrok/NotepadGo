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
	"notepad/internal/kanban"
	"notepad/internal/subscription"
	"notepad/internal/task"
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

// liveConfig holds every non-buffer, non-selection input that affects the
// live preview. Keeping it in a memo prevents unrelated note/group redraws
// (such as per-keystroke syncText, background drags, or paper sliders) from
// re-running the live preview.
type liveConfig struct {
	on               bool
	path             string
	subSummaryHidden bool
	showDoneTasks    bool
	peakDetails      bool
	size             float32
	look             string
	width            float32
	assetsVer        uint64
	reminderLead     int
	liveTick         uint64
}

// lineRange is a closed range of 0-based line numbers holding a caret.
type lineRange struct{ first, last int }

// lineIndex maps byte offsets to 0-based line numbers and line slices over a
// flat source string without locking or walking the editor's rope.
type lineIndex struct {
	starts []int
}

func buildLineIndex(src string, dst lineIndex) lineIndex {
	starts := append(dst.starts[:0], 0)
	for at := 0; ; {
		i := strings.IndexByte(src[at:], '\n')
		if i < 0 {
			break
		}
		at += i + 1
		starts = append(starts, at)
	}
	return lineIndex{starts: starts}
}

func (li lineIndex) count() int      { return len(li.starts) }
func (li lineIndex) start(l int) int { return li.starts[l] }

func (li lineIndex) line(src string, l int) string {
	a := li.starts[l]
	if l+1 < len(li.starts) {
		return src[a : li.starts[l+1]-1]
	}
	return src[a:]
}

func (li lineIndex) lineOf(off int) int {
	if off <= 0 || len(li.starts) <= 1 {
		return 0
	}
	i, found := slices.BinarySearch(li.starts, off)
	if found {
		return i
	}
	return i - 1
}

// lineCursor accelerates sequential ascending offset → line lookups to O(1).
type lineCursor struct {
	li   lineIndex
	line int
}

func (c *lineCursor) lineOf(off int) int {
	s := c.li.starts
	if l := c.line; l >= 0 && l < len(s) && off >= s[l] {
		if l+1 >= len(s) || off < s[l+1] {
			return l
		}
		if l+2 >= len(s) || off < s[l+2] {
			c.line = l + 1
			return l + 1
		}
	}
	l := c.li.lineOf(off)
	c.line = l
	return l
}

func caretLineRanges(b *editor.Buffer, li lineIndex, hasLI bool, sels []editor.Selection) []lineRange {
	if len(sels) == 0 {
		return nil
	}
	out := make([]lineRange, 0, len(sels))
	for _, sel := range sels {
		var a, z int
		if hasLI {
			a, z = li.lineOf(sel.Start()), li.lineOf(sel.End())
		} else {
			a, z = b.Pos(sel.Start()).Line, b.Pos(sel.End()).Line
		}
		out = append(out, lineRange{a, z})
	}
	if len(out) > 1 {
		slices.SortFunc(out, func(a, b lineRange) int {
			if a.first != b.first {
				return a.first - b.first
			}
			return a.last - b.last
		})
		merged := out[:1]
		for _, sp := range out[1:] {
			last := &merged[len(merged)-1]
			if sp.first <= last.last+1 {
				last.last = max(last.last, sp.last)
			} else {
				merged = append(merged, sp)
			}
		}
		out = merged
	}
	return out
}

func hasCaretLine(spans []lineRange, line int) bool {
	if len(spans) <= 8 {
		for _, sp := range spans {
			if line < sp.first {
				return false
			}
			if line <= sp.last {
				return true
			}
		}
		return false
	}
	i, _ := slices.BinarySearchFunc(spans, line, func(sp lineRange, l int) int {
		if sp.last < l {
			return -1
		}
		if sp.first > l {
			return 1
		}
		return 0
	})
	return i < len(spans) && line >= spans[i].first && line <= spans[i].last
}

func touchesCaret(spans []lineRange, first, last int) bool {
	if len(spans) <= 8 {
		for _, sp := range spans {
			if sp.first > last {
				return false
			}
			if sp.last >= first {
				return true
			}
		}
		return false
	}
	i, _ := slices.BinarySearchFunc(spans, first, func(sp lineRange, l int) int {
		if sp.last < l {
			return -1
		}
		return 1
	})
	return i < len(spans) && spans[i].first <= last
}

type blockKey struct {
	line        int
	height      float32
	label       string
	interactive bool
	hash        uint64
}

type replKey struct {
	start, end  int
	text        string
	color       s.Color
	width       float32
	label       string
	interactive bool
	hasContent  bool
}

type liveApplied struct {
	valid   bool
	cfg     liveConfig
	ver     uint64
	srcLen  int
	carets  []lineRange
	blocks  []blockKey
	repls   []replKey
	styles  []editor.LineStyle
	lines   []editor.LineBackground
	spans   []editor.TextBackground
	scratch liveMarks
	hashes  []uint64
}

func hashText(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func sameBlocks(prev []blockKey, cur []editor.Block, hashes []uint64) bool {
	if len(prev) != len(cur) {
		return false
	}
	for i, b := range cur {
		if prev[i] != (blockKey{b.Line, b.Height, b.Label, b.Interactive, hashes[i]}) {
			return false
		}
	}
	return true
}

func sameMovedBlocks(prev []blockKey, edBlocks, cur []editor.Block, hashes []uint64) bool {
	if len(prev) != len(cur) || len(edBlocks) != len(cur) {
		return false
	}
	for i, b := range cur {
		if edBlocks[i].Line != b.Line {
			return false
		}
		if prev[i] != (blockKey{b.Line, b.Height, b.Label, b.Interactive, hashes[i]}) {
			return false
		}
	}
	return true
}

func blockKeys(dst []blockKey, cur []editor.Block, hashes []uint64) []blockKey {
	dst = dst[:0]
	for i, b := range cur {
		dst = append(dst, blockKey{b.Line, b.Height, b.Label, b.Interactive, hashes[i]})
	}
	return dst
}

func sameRepls(prev []replKey, cur []editor.Replacement) bool {
	if len(prev) != len(cur) {
		return false
	}
	for i, r := range cur {
		if prev[i] != (replKey{r.Start, r.End, r.Text, r.Color, r.Width, r.Label, r.Interactive, r.Content != nil}) {
			return false
		}
	}
	return true
}

// sameShiftedRepls reports whether cur equals prev after a single-line edit
// inside [caretStart, caretEnd] of net byte change delta, with no replacement
// touching or overlapping that line. Under those conditions the editor's own
// moveRepls already shifted every replacement to match cur identically.
func sameShiftedRepls(prev []replKey, cur []editor.Replacement, caretStart, caretEnd, delta int) bool {
	if len(prev) != len(cur) {
		return false
	}
	for i, r := range cur {
		p := prev[i]
		if p.text != r.Text || p.color != r.Color || p.width != r.Width ||
			p.label != r.Label || p.interactive != r.Interactive || p.hasContent != (r.Content != nil) {
			return false
		}
		if r.End-r.Start != p.end-p.start {
			return false
		}
		switch {
		case r.End < caretStart:
			if r.Start != p.start || r.End != p.end {
				return false
			}
		case r.Start > caretEnd:
			if r.Start != p.start+delta || r.End != p.end+delta {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func replKeys(dst []replKey, cur []editor.Replacement) []replKey {
	dst = dst[:0]
	for _, r := range cur {
		dst = append(dst, replKey{r.Start, r.End, r.Text, r.Color, r.Width, r.Label, r.Interactive, r.Content != nil})
	}
	return dst
}

func (n *note) trackerTableBounds(markerLine int, match func(*parser.Document, *parser.Block) *parser.Block) (start, end int, version uint64, ok bool) {
	d, src, li := n.parsedMarkdown()
	if markerLine < 0 || markerLine >= li.count() {
		return 0, 0, 0, false
	}
	mStart := li.start(markerLine)
	for i := 1; i < d.Len(); i++ {
		bl := d.Block(i)
		if bl.Start > mStart {
			break
		}
		if bl.Kind == parser.HTMLBlock && li.lineOf(bl.Start) == markerLine {
			if next := match(d, bl); next != nil {
				tFirst := li.lineOf(next.Start)
				tEnd := next.End
				if tEnd > next.Start && src[tEnd-1] == '\n' {
					tEnd--
				}
				tLast := li.lineOf(tEnd)
				return li.start(tFirst), li.start(tLast) + len(li.line(src, tLast)), n.mdDocVer, true
			}
		}
	}
	return 0, 0, 0, false
}

// parsedMarkdown returns n's incrementally parsed Markdown document, its flat
// source string and its line-start index, reusing the cached result while the
// buffer version is unchanged.
func (n *note) parsedMarkdown() (*parser.Document, string, lineIndex) {
	b := n.code.Buffer
	ver := b.Version()
	if n.mdDoc != nil && n.mdBuf == b && n.mdDocVer == ver {
		return n.mdDoc, n.mdSrc, n.mdLines
	}
	src := b.String()
	if n.mdDoc == nil {
		n.mdDoc = parser.New(markdownSyntax)
	}
	n.mdDoc.Set(src)
	n.mdBuf = b
	n.mdDocVer = ver
	n.mdSrc = src
	n.mdLines = buildLineIndex(src, n.mdLines)
	return n.mdDoc, src, n.mdLines
}

// livePreview follows the text and the carets of n's editor with its
// live preview, or takes it away as it is turned off.
func (n *note) livePreview() {
	n.post = n.ws.posting(ui.Current().Post)
	hover := newSubscriptionHover(n.code)
	cfg := ui.NewMemo(func() liveConfig {
		n.ver.Get()
		if !n.liveOn() {
			return liveConfig{}
		}
		c := liveConfig{
			on:               true,
			path:             n.path,
			subSummaryHidden: n.subSummaryHidden,
			showDoneTasks:    n.showDoneTasks,
			peakDetails:      n.peakDetails,
			assetsVer:        assetsVer.Get(),
		}
		if n.width != nil {
			c.width = textWidth(n.width.Get().Width)
		}
		if n.liveTick != nil {
			c.liveTick = n.liveTick.Get()
		}
		if n.ws != nil {
			n.ws.ver.Get()
			n.ws.group().ver.Get()
			c.look = n.ws.codeLook()
			c.size = n.ws.textSize()
			c.reminderLead = n.reminderLead()
		}
		return c
	})
	bufVer := ui.NewMemo(func() uint64 {
		if !cfg.Get().on {
			return 0
		}
		return n.code.Version()
	})
	carets := ui.NewMemoFunc(func() []lineRange {
		if !cfg.Get().on {
			return nil
		}
		ver := bufVer.Get()
		sels := n.code.Selections()
		b := n.code.Buffer
		hasLI := n.mdDoc != nil && n.mdBuf == b && n.mdDocVer == ver
		return caretLineRanges(b, n.mdLines, hasLI, sels)
	}, slices.Equal)
	var prev liveApplied
	ui.Effect(func() {
		c := cfg.Get()
		var ver uint64
		var spans []lineRange
		if c.on {
			ver = bufVer.Get()
			spans = carets.Get()
		}
		ui.Untrack(func() struct{} {
			n.applyLive(c, ver, spans, hover, &prev)
			return struct{}{}
		})
	})
}

// applyLive gives n's editor the marks of its live preview, at the
// editor's text size and in the code colors of the look, its pictures as
// wide as the editor's width allows, or none.
func (n *note) applyLive(c liveConfig, ver uint64, caretSpans []lineRange, hover *subscriptionHover, prev *liveApplied) {
	if !c.on {
		*prev = liveApplied{}
		if len(n.code.Replacements()) == 0 && len(n.code.Blocks()) == 0 &&
			len(n.code.LineStyles()) == 0 && len(n.liveLines) == 0 &&
			len(n.code.TextBackgrounds) == 0 {
			return
		}
		n.code.SetReplacements(nil)
		n.code.SetBlocks(nil)
		n.code.SetLineStyles(nil)
		n.liveLines = nil
		n.composeLineBackgrounds()
		n.code.TextBackgrounds = nil
		n.code.Refresh()
		return
	}
	size := c.size
	if size <= 0 {
		size = 13
	}
	n.md.Theme = &markdown.Theme{FontSize: size, CodeColors: previewCode[c.look]}
	n.md.InlineMath = n.mathObject
	n.md.Extensions = markdownSyntax
	prev.hashes = n.liveMarks(size, c.width, caretSpans, hover, &prev.scratch, prev.hashes[:0])
	m := &prev.scratch
	sameCfg := prev.valid && prev.cfg == c
	sameDoc := sameCfg && prev.ver == ver
	var replsChanged, blocksChanged bool
	switch {
	case sameDoc:
		replsChanged = !sameRepls(prev.repls, m.repls)
		blocksChanged = !sameBlocks(prev.blocks, m.blocks, prev.hashes)
	case sameCfg:
		if len(m.blocks) == 0 && len(prev.blocks) == 0 {
			blocksChanged = false
		} else {
			blocksChanged = !sameMovedBlocks(prev.blocks, n.code.Blocks(), m.blocks, prev.hashes)
		}
		if len(m.repls) == 0 && len(prev.repls) == 0 {
			replsChanged = false
		} else if len(caretSpans) == 1 && slices.Equal(prev.carets, caretSpans) &&
			caretSpans[0].first == caretSpans[0].last && caretSpans[0].first < n.mdLines.count() {
			l := caretSpans[0].first
			cStart := n.mdLines.start(l)
			cEnd := cStart + len(n.mdLines.line(n.mdSrc, l))
			replsChanged = !sameShiftedRepls(prev.repls, m.repls, cStart, cEnd, len(n.mdSrc)-prev.srcLen)
		} else {
			replsChanged = true
		}
	default:
		replsChanged = len(m.repls) > 0 || len(prev.repls) > 0
		blocksChanged = len(m.blocks) > 0 || len(prev.blocks) > 0
	}
	stylesChanged := !prev.valid || !slices.Equal(prev.styles, m.styles)
	linesChanged := !prev.valid || !slices.Equal(prev.lines, m.lines)
	spansChanged := !prev.valid || !slices.Equal(prev.spans, m.spans)
	if !prev.valid && len(m.repls) == 0 && len(n.code.Replacements()) == 0 &&
		len(m.blocks) == 0 && len(n.code.Blocks()) == 0 &&
		len(m.styles) == 0 && len(n.code.LineStyles()) == 0 &&
		len(m.lines) == 0 && len(n.liveLines) == 0 &&
		len(m.spans) == 0 && len(n.code.TextBackgrounds) == 0 {
		prev.valid, prev.cfg, prev.ver, prev.srcLen = true, c, ver, len(n.mdSrc)
		prev.carets = append(prev.carets[:0], caretSpans...)
		clear(m.repls)
		clear(m.blocks)
		return
	}
	if !replsChanged {
		prev.repls = replKeys(prev.repls, m.repls)
	}
	if !blocksChanged {
		prev.blocks = blockKeys(prev.blocks, m.blocks, prev.hashes)
	}
	if !replsChanged && !blocksChanged && !stylesChanged && !linesChanged && !spansChanged {
		prev.valid, prev.cfg, prev.ver, prev.srcLen = true, c, ver, len(n.mdSrc)
		prev.carets = append(prev.carets[:0], caretSpans...)
		clear(m.repls)
		clear(m.blocks)
		return
	}
	if replsChanged {
		n.code.SetReplacements(m.repls)
		prev.repls = replKeys(prev.repls, m.repls)
	}
	if blocksChanged {
		n.code.SetBlocks(m.blocks)
		prev.blocks = blockKeys(prev.blocks, m.blocks, prev.hashes)
	}
	if stylesChanged {
		n.code.SetLineStyles(m.styles)
		prev.styles = append(prev.styles[:0], m.styles...)
	}
	if linesChanged {
		prev.lines = append(prev.lines[:0], m.lines...)
		n.liveLines = prev.lines
		n.composeLineBackgrounds()
	}
	if spansChanged {
		prev.spans = append(prev.spans[:0], m.spans...)
		n.code.TextBackgrounds = prev.spans
	}
	clear(m.repls)
	clear(m.blocks)
	prev.valid, prev.cfg, prev.ver, prev.srcLen = true, c, ver, len(n.mdSrc)
	prev.carets = append(prev.carets[:0], caretSpans...)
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
// limit), filling m's slices for reuse and returning one content hash per
// block.
func (n *note) liveMarks(size, width float32, caretSpans []lineRange, hover *subscriptionHover, m *liveMarks, hashes []uint64) []uint64 {
	m.repls = m.repls[:0]
	m.blocks = m.blocks[:0]
	m.styles = m.styles[:0]
	m.lines = m.lines[:0]
	m.spans = m.spans[:0]
	d, src, li := n.parsedMarkdown()
	lc := lineCursor{li: li}
	lineOf := lc.lineOf
	lineStart := li.start
	lineCount := li.count()
	// lastLine is the line of a block's last byte, its newline aside.
	lastLine := func(bl *parser.Block) int {
		end := bl.End
		if end > bl.Start && src[end-1] == '\n' {
			end--
		}
		return lineOf(end)
	}
	hasCaret := func(l int) bool { return hasCaretLine(caretSpans, l) }
	touched := func(first, last int) bool { return touchesCaret(caretSpans, first, last) }
	hide := func(start, end int) {
		if start < end && !hasCaret(lineOf(start)) {
			m.repls = append(m.repls, editor.Replacement{Start: start, End: end})
		}
	}
	// inPlaceBlock shows what draw makes in place of lines first to last,
	// while no caret is on them; a click on non-interactive parts puts the
	// caret there. When ignoreInput is true, draw takes no input.
	inPlaceBlock := func(first, last int, height float32, label string, ignoreInput bool, contentHash uint64, draw func(line int)) {
		if touched(first, last) {
			return
		}
		start := lineStart(first)
		end := len(src)
		if last+1 < lineCount {
			end = lineStart(last + 1)
		}
		m.repls = append(m.repls, editor.Replacement{Start: start, End: end})
		hashes = append(hashes, contentHash)
		m.blocks = append(m.blocks, editor.Block{Line: first, Height: height, Label: label, Interactive: true,
			Content: func(e ui.Element, b editor.Block) {
				e.Children(func() {
					ui.Box().KeepFocus().Style(s.Width(s.Fill), s.Padding(4, 0), s.Cursor(s.CursorText)).
						OnClick(func() {
							off := n.code.Buffer.Offset(editor.Pos{Line: b.Line})
							n.code.Select(off, off)
							n.code.Refresh()
						}).
						Children(func() {
							box := ui.Box().Style(s.Width(s.Fill))
							if ignoreInput {
								// What it draws takes no press: a click goes to
								// the box, to edit.
								box.IgnoreInput(true)
							}
							box.Children(func() { draw(b.Line) })
						})
				})
			}})
	}
	// inPlace shows what draw makes in place of lines first to last, but
	// while a caret is on them; a click on it puts the caret there.
	inPlace := func(first, last int, height float32, label string, contentHash uint64, draw func()) {
		inPlaceBlock(first, last, height, label, true, contentHash, func(int) { draw() })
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
	var rowHeights map[int]float32 // line → height of its rows, × its font's size
	inlineMath := func(x *parser.Inline, fsz, lh float32) {
		line := lineOf(x.Start)
		if hasCaret(line) || lineOf(max(x.Start, x.End-1)) != line || strings.TrimSpace(x.Text) == "" {
			return
		}
		a := mathAsset(x.Text, x.Display, fsz, n.post)
		if a == nil || a.err != nil {
			return
		}
		formulas = append(formulas, formula{x.Start, x.End, a, fsz, line})
		need := min(max(lh, (a.h+6)/fsz), maxMathRows)
		if rowHeights == nil {
			rowHeights = map[int]float32{}
		}
		rowHeights[line] = max(rowHeights[line], need)
	}
	skip := -1 // blocks before it are drawn in place, as a table's cells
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
			} else if u := last + 1; u < lineCount && isSetextLine(li.line(src, u)) && !hasCaret(u) {
				hide(lineStart(u), lineStart(u)+len(li.line(src, u))) // its === or --- line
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
					inPlace(first, last, assetHeight(as, width), "Picture", hashText(src[bl.Start:bl.End]), func() {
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
			inPlace(first, last, assetHeight([]*asset{f}, width), "Formula", hashText(tex), func() {
				ui.Column().Style(assetBox, s.Align(s.Center)).Children(func() {
					assetView(f, "Formula", "Formula", width)
				})
			})
		case parser.ThematicBreak:
			inPlace(first, last, 12, "Horizontal rule", 0, func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(5, 0)).Children(func() { ui.Box().Style(ruleLine) })
			})
		case parser.HTMLBlock:
			if next := subscriptionTable(d, bl); next != nil {
				skip = next.Next
				tableLast := lastLine(next)
				if !touched(first, tableLast) {
					if subNow.IsZero() {
						subNow = ui.Current().Now().Local()
						watchSubscriptionDay(subNow, n.touchLive)
					}
					rep := subscription.FromTable(d, bl.Next, subNow)
					fold := subscriptionFold{hidden: n.subSummaryHidden, toggle: func() {
						n.subSummaryHidden = !n.subSummaryHidden
						n.touchView()
						n.ws.touch()
					}}
					inPlaceBlock(first, tableLast, subscriptionHeight(rep, size, width, fold.hidden), "Subscriptions", false, hashText(src[bl.Start:next.End]), func(line int) {
						onAction := func(action string, it subscription.Item) {
							if start, end, version, ok := n.trackerTableBounds(line, subscriptionTable); ok {
								n.subscriptionAction(start, end, version, action, it)
							}
						}
						rem := subscriptionReminders{
							lead: n.reminderLead,
							snoozeUntil: func(it subscription.Item) time.Time {
								if start, _, _, ok := n.trackerTableBounds(line, subscriptionTable); ok {
									return n.snoozeUntil(start, it)
								}
								return time.Time{}
							},
						}
						subscriptionViewWith(rep, size, width, onAction, rem, hover, fold)
					})
				}
			} else if next, warn := accountTable(d, bl); next != nil {
				skip = next.Next
				tableLast := lastLine(next)
				if !touched(first, tableLast) {
					if subNow.IsZero() {
						subNow = ui.Current().Now().Local()
						watchSubscriptionDay(subNow, n.touchLive)
					}
					rep := account.FromTable(d, bl.Next, subNow)
					inPlaceBlock(first, tableLast, accountHeight(rep, size, width), "Accounts", false, hashText(src[bl.Start:next.End]), func(line int) {
						onAction := func(action string, it account.Item) {
							if start, end, version, ok := n.trackerTableBounds(line, func(d *parser.Document, bl *parser.Block) *parser.Block {
								t, _ := accountTable(d, bl)
								return t
							}); ok {
								n.accountAction(start, end, version, action, it)
							}
						}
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
						ui.OnCleanup(ui.Current().After(delay, n.touchLive))
					}
					rep := task.FromTable(d, bl.Next, taskNow)
					showDone := n.showDoneTasks
					inPlaceBlock(first, tableLast, taskHeight(rep, size, showDone), "Tasks", false, hashText(src[bl.Start:next.End]), func(line int) {
						tr := taskTracker{now: taskNow, lead: n.reminderLead(), showDone: showDone, hover: hover,
							onAction: func(action string, it task.Item) {
								if start, end, version, ok := n.trackerTableBounds(line, taskTable); ok {
									n.taskAction(start, end, version, action, it)
								}
							},
							toggle: func() {
								n.showDoneTasks = !n.showDoneTasks
								n.touchView()
								n.ws.touch()
							},
						}
						taskView(rep, size, tr)
					})
				}
			} else if next, lanes := kanbanTable(d, bl); next != nil {
				skip = next.Next
				tableLast := lastLine(next)
				if !touched(first, tableLast) {
					// Due times count minutes, so refresh on the minute.
					if taskNow.IsZero() {
						taskNow = ui.Current().Now().Local()
						delay := taskNow.Truncate(time.Minute).Add(time.Minute).Sub(taskNow)
						ui.OnCleanup(ui.Current().After(delay, n.touchLive))
					}
					rep := kanban.FromTable(d, bl.Next, lanes, taskNow)
					names := make([]string, len(rep.Lanes))
					for i, l := range rep.Lanes {
						names[i] = l.Name
					}
					inPlaceBlock(first, tableLast, kanbanHeight(rep, size, width), "Kanban", false, hashText(src[bl.Start:next.End]), func(line int) {
						kanbanView(rep, size, width, kanbanTracker{now: taskNow, lead: n.reminderLead(), board: kanbanBoardID{n, line}, drag: n.kanbanDrag, hover: hover,
							onAction: func(a kanbanAct) {
								if start, end, version, ok := n.trackerTableBounds(line, kanbanTableOnly); ok {
									n.kanbanAction(start, end, version, names, a)
								}
							},
						})
					})
				}
			}
		case parser.Table:
			skip = bl.Next
			text := src[bl.Start:bl.End]
			inPlace(first, last, float32(last-first)*size*2.2, "Table", hashText(text), func() { markdown.View(text, &n.md) })
		case parser.CodeBlock:
			if !bl.Fenced {
				continue
			}
			if strings.EqualFold(bl.Language(), "peak-hours") && !bl.Open && !touched(first, last) {
				lines := d.Lines(i)
				if schedule, ok := parsePeakHours(lines); ok {
					// All schedules in this preview share a single minute timer.
					if peakNow.IsZero() {
						peakNow = ui.Current().Now().UTC()
						delay := peakNow.Truncate(time.Minute).Add(time.Minute).Sub(peakNow)
						ui.OnCleanup(ui.Current().After(delay, n.touchLive))
					}
					label := "Peak hours"
					if schedule.title != "" {
						label = schedule.title + " peak hours"
					}
					inPlaceBlock(first, last, peakHoursHeight(size, n.peakDetails, schedule.title != ""), label, false, hashText(lines), func(int) {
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
					lines := d.Lines(i)
					dg := diagramAsset(lines, n.post)
					inPlace(first, last, assetHeight([]*asset{dg}, width), "Diagram", hashText(lines), func() {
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
				m.repls = append(m.repls, editor.Replacement{Start: open, End: open + len(li.line(src, first)),
					Text: bl.Language(), Color: s.Palette.TextMuted})
				if last > first {
					if endLine := li.line(src, last); isFence(endLine) {
						hide(lineStart(last), lineStart(last)+len(endLine))
					}
				}
			}
		case parser.Quote:
			if d.Block(bl.Parent).Kind == parser.Quote {
				continue // its lines are its parent's
			}
			for l := first; l <= last; l++ {
				if hasCaret(l) {
					continue
				}
				line, at := li.line(src, l), lineStart(l)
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
			if d.Block(bl.Parent).Ordered || hasCaret(first) {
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
	if len(rowHeights) > 0 {
		headings := m.styles
		for line, lh := range rowHeights {
			k, found := slices.BinarySearchFunc(headings, line, func(st editor.LineStyle, l int) int { return st.Line - l })
			switch {
			case found:
				m.styles[k].LineHeight = max(m.styles[k].LineHeight, lh)
			case lh > 1.5:
				m.styles = append(m.styles, editor.LineStyle{Line: line, LineHeight: lh})
			}
		}
		if len(m.styles) > len(headings) {
			slices.SortFunc(m.styles, func(a, b editor.LineStyle) int { return a.Line - b.Line })
		}
	}
	if !slices.IsSortedFunc(m.repls, func(a, b editor.Replacement) int { return a.Start - b.Start }) {
		slices.SortFunc(m.repls, func(a, b editor.Replacement) int { return a.Start - b.Start })
	}
	return hashes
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
