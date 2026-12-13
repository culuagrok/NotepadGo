package app

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

type mobileFormatKind uint8

const (
	formatChecklist mobileFormatKind = iota
	formatHeading
	formatBold
	formatItalic
	formatBullet
	formatCode
	formatQuote
	formatStrike
	formatLink
	formatIndent
	formatOutdent
)

type mobileFormatSpec struct {
	kind  mobileFormatKind
	icon  string
	label string
}

var mobileFormatTools = []mobileFormatSpec{
	{formatChecklist, "checklist", "Checklist"},
	{formatHeading, "heading", "Heading"},
	{formatBold, "bold", "Bold"},
	{formatItalic, "italic", "Italic"},
	{formatBullet, "bullet", "Bullet list"},
	{formatCode, "code", "Code"},
	{formatQuote, "quote", "Quote"},
	{formatStrike, "strike", "Strikethrough"},
	{formatLink, "link", "Link"},
	{formatIndent, "indent", "Indent"},
	{formatOutdent, "outdent", "Outdent"},
}

var mobileFormatIconPaths = map[string]string{
	"checklist":    "M4 7l2 2 4-4M4 17l2 2 4-4M13 7h7M13 17h7",
	"heading":      "M6 5v14M18 5v14M6 12h12",
	"bold":         "M7 5h6a3.5 3.5 0 0 1 0 7H7zM7 12h7a3.5 3.5 0 0 1 0 7H7z",
	"italic":       "M11 5h6M7 19h6M14 5l-4 14",
	"bullet":       "M4 7h.01M4 12h.01M4 17h.01M9 7h11M9 12h11M9 17h11",
	"code":         "M9 7l-5 5 5 5M15 7l5 5-5 5",
	"quote":        "M5 6v12M10 8h9M10 12h9M10 16h6",
	"strike":       "M4 12h16M7 6h10M12 6v4M12 14v4",
	"link":         "M10 13a4 4 0 0 0 5.7 0l2.8-2.8a4 4 0 0 0-5.7-5.7L11.2 6M14 11a4 4 0 0 0-5.7 0L5.5 13.8a4 4 0 0 0 5.7 5.7L12.8 18",
	"indent":       "M4 6h16M11 10h9M11 14h9M4 18h16M4 9l3 3-3 3",
	"outdent":      "M4 6h16M11 10h9M11 14h9M4 18h16M7 9l-3 3 3 3",
	"checkbox-off": "M6 4h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z",
	"checkbox-on":  "M6 4h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM8 12l3 3 5-6",
}

var mobileFormatSymbols = map[string]*ui.SVG{}

func mobileFormatSVG(name string) *ui.SVG {
	if mobileFormatSymbols[name] == nil {
		svg, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="` + mobileFormatIconPaths[name] + `"/></svg>`))
		if err != nil {
			panic(err)
		}
		mobileFormatSymbols[name] = svg
	}
	return mobileFormatSymbols[name]
}

// mobileFormatBar renders the horizontally scrollable Markdown formatting strip
// directly above the editing action bar when the keyboard is up.
func (a *mobileApp) mobileFormatBar(d *mobileNote) {
	n := d.editor
	mobileDivider()
	ui.Row().Key("mobile-format-bar").Role(ui.RoleToolbar).Label("Markdown formatting").Orientation(ui.Horizontal).Scrollbars(false).
		Style(s.Width(s.Fill), s.Overflow(s.ScrollX), s.NoShrink(true), s.Padding(2, 6), s.Gap(2), s.Align(s.Center)).
		Children(func() {
			for _, tool := range mobileFormatTools {
				spec := tool
				active := func() bool {
					n.code.Version()
					return mobileFormatActive(n.code.Buffer, n.code.Selections(), spec.kind)
				}
				ui.ButtonBase().Key("fmt-" + spec.icon).Label(spec.label).KeepFocus().Checked(active).
					Style(
						s.Width(48), s.Height(48), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center), s.Radius(12),
						s.TextColor(s.Palette.Accent),
						s.Background(func() s.Color {
							if active() {
								return s.Palette.Accent.Alpha(.15)
							}
							return s.Transparent
						}),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
						s.Pressed(s.Background(s.Palette.SurfacePressed)),
					).
					OnClick(func() { a.applyMobileFormat(d, spec.kind) }).
					Children(func() {
						ui.Icon(mobileFormatSVG(spec.icon)).Style(s.Width(20), s.Height(20))
					})
			}
		})
}

// applyMobileFormat applies a single undoable Markdown formatting action to d's
// editor and queues mobile autosave.
func (a *mobileApp) applyMobileFormat(d *mobileNote, kind mobileFormatKind) {
	n := d.editor
	edits, sels := computeMobileFormat(n.code.Buffer, n.code.Selections(), kind)
	if len(edits) == 0 {
		return
	}
	n.code.Buffer.Edit(edits...)
	if len(sels) > 0 {
		n.code.SetSelections(sels...)
	}
	n.code.Refresh()
	a.edited(d)
}

// mobileEditorInput handles mobile-specific editing ergonomics such as
// continuing or exiting Markdown checklists on Enter.
func (a *mobileApp) mobileEditorInput(d *mobileNote, ev editor.InputEvent) bool {
	if !((ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0) ||
		(ev.Kind == editor.InputText && ev.Text == "\n")) {
		return false
	}
	n := d.editor
	sels := n.code.Selections()
	if len(sels) != 1 || !sels[0].Empty() {
		return false
	}
	b := n.code.Buffer
	pos := b.Pos(sels[0].Head)
	if inFencedCodeBlock(b, pos.Line) {
		return false
	}
	line := b.Line(pos.Line)
	info, ok := parseTaskLine(line)
	if !ok || pos.Col < info.contentStart {
		return false
	}
	lineStart := b.Offset(editor.Pos{Line: pos.Line})
	if strings.TrimSpace(line[info.contentStart:]) == "" && pos.Col == len(line) {
		// Enter on an empty task item exits the checklist.
		b.Edit(editor.Edit{Start: lineStart, End: lineStart + len(line), Text: ""})
		n.code.Select(lineStart, lineStart)
		n.code.Refresh()
		a.edited(d)
		return true
	}
	prefix := "\n" + line[:info.indentEnd] + string(info.marker) + " [ ] "
	at := sels[0].Head
	b.Edit(editor.Edit{Start: at, End: at, Text: prefix})
	next := at + len(prefix)
	n.code.Select(next, next)
	n.code.Refresh()
	a.edited(d)
	return true
}

// mobileLive combines Markdown live preview (when enabled) with interactive
// mobile Markdown checklists in both reading and editing modes.
func (a *mobileApp) mobileLive(d *mobileNote, ed ui.Element) {
	n := d.editor
	n.post = ui.Current().Post
	ui.Effect(func() {
		n.ver.Get()
		on := n.liveOn()
		paper := n.paper
		editing := ed.Focused()
		var size, width float32
		var look string
		if !paper {
			n.code.Version()
			n.code.Selections()
		}
		if on {
			if n.width != nil {
				width = n.width.Get().Width
			}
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
			a.applyMobileLive(d, on, paper, editing, size, look, width)
			return struct{}{}
		})
	})
}

// mobileLiveMaxBytes caps live Markdown preview and inline checklist scanning
// so huge imported files stay responsive while typing on phones.
const (
	mobileLiveMaxBytes = 256 * 1024
	mobileMaxLiveTasks = 2000
)

func (a *mobileApp) applyMobileLive(d *mobileNote, on, paper, editing bool, size float32, look string, width float32) {
	n := d.editor
	if size <= 0 {
		size = 17
	}
	var m liveMarks
	tooLarge := n.code.Buffer.Len() > mobileLiveMaxBytes
	if on && !tooLarge {
		n.md.Theme = &markdown.Theme{FontSize: size, CodeColors: previewCode[look]}
		m = n.liveMarks(size, textWidth(width))
	}
	if !paper && !tooLarge {
		tasks := findMarkdownTasksCapped(n.code.Buffer.String(), mobileMaxLiveTasks)
		if len(tasks) > 0 {
			sels := n.code.Selections()
			filtered := m.repls[:0]
			for _, r := range m.repls {
				if !overlapsAnyTask(tasks, r.Start, r.End) {
					filtered = append(filtered, r)
				}
			}
			m.repls = filtered
			for _, t := range tasks {
				if editing && selectionOverlapsMarker(sels, t.markerStart, t.markerEnd) {
					continue
				}
				m.repls = append(m.repls, a.mobileTaskBox(d, t, size))
			}
			slices.SortFunc(m.repls, func(x, y editor.Replacement) int { return x.Start - y.Start })
		}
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

// overlapsAnyTask reports whether [start, end) overlaps any task marker in
// tasks, which must be sorted by markerStart and non-overlapping.
func overlapsAnyTask(tasks []markdownTask, start, end int) bool {
	if len(tasks) == 0 || start >= end {
		return false
	}
	i, _ := slices.BinarySearchFunc(tasks, start, func(t markdownTask, target int) int {
		if t.markerEnd <= target {
			return -1
		}
		return 1
	})
	return i < len(tasks) && tasks[i].markerStart < end
}

func selectionOverlapsMarker(sels []editor.Selection, start, end int) bool {
	for _, sel := range sels {
		lo, hi := sel.Start(), sel.End()
		if lo == hi {
			if lo > start && lo < end {
				return true
			}
			continue
		}
		if lo < end && hi > start {
			return true
		}
	}
	return false
}

func mobileTaskLabel(text string) string {
	t := strings.TrimSpace(text)
	if t == "" {
		return "Task"
	}
	runes := 0
	for i := range t {
		if runes >= 60 {
			return "Task: " + t[:i] + "…"
		}
		runes++
	}
	return "Task: " + t
}

func (a *mobileApp) mobileTaskBox(d *mobileNote, task markdownTask, fontSize float32) editor.Replacement {
	label := mobileTaskLabel(task.text)
	checked := task.checked
	iconName := "checkbox-off"
	color := s.Palette.TextMuted
	if checked {
		iconName = "checkbox-on"
		color = s.Palette.Accent
	}
	iconSize := max(float32(20), min(fontSize*1.05, 34))
	replWidth := max(float32(30), fontSize*1.45)
	return editor.Replacement{
		Start:       task.markerStart,
		End:         task.markerEnd,
		Width:       replWidth,
		Label:       label,
		Interactive: true,
		Content: func(e ui.Element, r editor.Replacement) {
			e.KeepFocus().Role(ui.RoleCheckBox).Checked(checked).
				Style(
					s.Align(s.Center), s.Justify(s.Center),
					s.Radius(6), s.Cursor(s.CursorPointer),
					s.TextColor(color),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.Pressed(s.Background(s.Palette.SurfacePressed)),
				).
				OnClick(func() {
					a.toggleTaskCheckbox(d, r.End-2)
				})
			ui.Icon(mobileFormatSVG(iconName)).Style(s.Width(iconSize), s.Height(iconSize))
		},
	}
}

// toggleTaskCheckbox flips the single checkbox state byte (' ' <-> 'x') at
// stateOffset in d's buffer as one undoable edit and queues autosave.
func (a *mobileApp) toggleTaskCheckbox(d *mobileNote, stateOffset int) {
	n := d.editor
	b := n.code.Buffer
	if stateOffset < 0 || stateOffset+1 > b.Len() {
		return
	}
	cur := b.Slice(stateOffset, stateOffset+1)
	var next string
	switch cur {
	case " ":
		next = "x"
	case "x", "X":
		next = " "
	default:
		return
	}
	b.Edit(editor.Edit{Start: stateOffset, End: stateOffset + 1, Text: next})
	n.code.Refresh()
	a.edited(d)
}

// taskLine describes a parsed Markdown task list prefix within a single line.
type taskLine struct {
	indentEnd    int
	marker       byte
	boxStart     int
	stateOffset  int
	boxEnd       int
	contentStart int
	checked      bool
}

// parseTaskLine parses a Markdown task item prefix on line (without '\n').
func parseTaskLine(line string) (taskLine, bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return taskLine{}, false
	}
	m := line[i]
	if m != '-' && m != '*' && m != '+' {
		return taskLine{}, false
	}
	j := i + 1
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	if j == i+1 || j+3 > len(line) || line[j] != '[' || line[j+2] != ']' {
		return taskLine{}, false
	}
	st := line[j+1]
	if st != ' ' && st != 'x' && st != 'X' {
		return taskLine{}, false
	}
	k := j + 3
	if k < len(line) && line[k] != ' ' && line[k] != '\t' {
		return taskLine{}, false
	}
	content := k
	if k < len(line) {
		content = k + 1
	}
	return taskLine{
		indentEnd:    i,
		marker:       m,
		boxStart:     j,
		stateOffset:  j + 1,
		boxEnd:       k,
		contentStart: content,
		checked:      st == 'x' || st == 'X',
	}, true
}

type markdownTask struct {
	line        int
	markerStart int
	markerEnd   int
	stateOffset int
	checked     bool
	text        string
}

// findMarkdownTasks scans src for Markdown task items outside fenced code blocks.
func findMarkdownTasks(src string) []markdownTask {
	return findMarkdownTasksCapped(src, 0)
}

func findMarkdownTasksCapped(src string, limit int) []markdownTask {
	var out []markdownTask
	var fenceChar byte
	fenceLen := 0
	lineNum := 0
	off := 0
	for off <= len(src) {
		end := strings.IndexByte(src[off:], '\n')
		var line string
		if end < 0 {
			line = src[off:]
		} else {
			line = src[off : off+end]
		}
		if ch, n, ok := parseFenceLine(line); ok {
			if fenceLen == 0 {
				fenceChar, fenceLen = ch, n
			} else if ch == fenceChar && n >= fenceLen && strings.TrimSpace(line[fencePrefixEnd(line, ch):]) == "" {
				fenceChar, fenceLen = 0, 0
			}
		} else if fenceLen == 0 {
			if info, ok := parseTaskLine(line); ok {
				out = append(out, markdownTask{
					line:        lineNum,
					markerStart: off + info.indentEnd,
					markerEnd:   off + info.boxEnd,
					stateOffset: off + info.stateOffset,
					checked:     info.checked,
					text:        line[info.contentStart:],
				})
				if limit > 0 && len(out) >= limit {
					break
				}
			}
		}
		if end < 0 {
			break
		}
		off += end + 1
		lineNum++
	}
	return out
}

func inFencedCodeBlock(b *editor.Buffer, targetLine int) bool {
	var fenceChar byte
	fenceLen := 0
	for l := 0; l < targetLine && l < b.LineCount(); l++ {
		line := b.Line(l)
		if ch, n, ok := parseFenceLine(line); ok {
			if fenceLen == 0 {
				fenceChar, fenceLen = ch, n
			} else if ch == fenceChar && n >= fenceLen && strings.TrimSpace(line[fencePrefixEnd(line, ch):]) == "" {
				fenceChar, fenceLen = 0, 0
			}
		}
	}
	return fenceLen > 0
}

func parseFenceLine(line string) (byte, int, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, false
	}
	ch := line[i]
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	if j-i < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.IndexByte(line[j:], '`') >= 0 {
		return 0, 0, false
	}
	return ch, j - i, true
}

func fencePrefixEnd(line string, ch byte) int {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	for i < len(line) && line[i] == ch {
		i++
	}
	return i
}

func parseBulletPrefix(line string) (indentEnd, contentStart int, marker byte, ok bool) {
	if _, isTask := parseTaskLine(line); isTask {
		return 0, 0, 0, false
	}
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return 0, 0, 0, false
	}
	m := line[i]
	if m != '-' && m != '*' && m != '+' {
		return 0, 0, 0, false
	}
	if i+1 >= len(line) || (line[i+1] != ' ' && line[i+1] != '\t') {
		return 0, 0, 0, false
	}
	return i, i + 2, m, true
}

func parseOrderedPrefix(line string) (indentEnd, contentStart int, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	j := i
	for j < len(line) && line[j] >= '0' && line[j] <= '9' {
		j++
	}
	if j == i || j+1 >= len(line) || (line[j] != '.' && line[j] != ')') {
		return 0, 0, false
	}
	if line[j+1] != ' ' && line[j+1] != '\t' {
		return 0, 0, false
	}
	return i, j + 2, true
}

func parseHeadingPrefix(line string) (indentEnd, level, contentStart int, ok bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	j := i
	for j < len(line) && j-i < 6 && line[j] == '#' {
		j++
	}
	if j == i {
		return 0, 0, 0, false
	}
	if j < len(line) && line[j] != ' ' && line[j] != '\t' {
		return 0, 0, 0, false
	}
	content := j
	if j < len(line) {
		content = j + 1
	}
	return i, j - i, content, true
}

func parseQuotePrefix(line string) (indentEnd, contentStart int, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != '>' {
		return 0, 0, false
	}
	content := i + 1
	if content < len(line) && line[content] == ' ' {
		content++
	}
	return i, content, true
}

func lineIndentEnd(line string) int {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

func lineRangeForSelection(b *editor.Buffer, sel editor.Selection) (int, int) {
	lo, hi := sel.Start(), sel.End()
	first := b.Pos(lo).Line
	if lo == hi {
		return first, first
	}
	endPos := b.Pos(hi)
	last := endPos.Line
	if endPos.Col == 0 && last > first {
		last--
	}
	return first, last
}

func selectedLines(b *editor.Buffer, sels []editor.Selection) []int {
	seen := map[int]bool{}
	var lines []int
	for _, sel := range sels {
		first, last := lineRangeForSelection(b, sel)
		for l := first; l <= last; l++ {
			if !seen[l] {
				seen[l] = true
				lines = append(lines, l)
			}
		}
	}
	slices.Sort(lines)
	return lines
}

func activeLines(b *editor.Buffer, lines []int) []int {
	if len(lines) <= 1 {
		return lines
	}
	var nonBlank []int
	for _, l := range lines {
		if strings.TrimSpace(b.Line(l)) != "" {
			nonBlank = append(nonBlank, l)
		}
	}
	if len(nonBlank) == 0 {
		return lines
	}
	return nonBlank
}

// mobileFormatActive reports whether the primary selection currently carries
// the given Markdown formatting, for toolbar highlight and assistive state.
func mobileFormatActive(b *editor.Buffer, sels []editor.Selection, kind mobileFormatKind) bool {
	if len(sels) == 0 {
		return false
	}
	primary := sels[len(sels)-1]
	switch kind {
	case formatChecklist:
		lines := activeLines(b, selectedLines(b, []editor.Selection{primary}))
		for _, l := range lines {
			if _, ok := parseTaskLine(b.Line(l)); !ok {
				return false
			}
		}
		return len(lines) > 0
	case formatHeading:
		lines := activeLines(b, selectedLines(b, []editor.Selection{primary}))
		for _, l := range lines {
			if _, _, _, ok := parseHeadingPrefix(b.Line(l)); !ok {
				return false
			}
		}
		return len(lines) > 0
	case formatBullet:
		lines := activeLines(b, selectedLines(b, []editor.Selection{primary}))
		for _, l := range lines {
			if _, _, _, ok := parseBulletPrefix(b.Line(l)); !ok {
				return false
			}
		}
		return len(lines) > 0
	case formatQuote:
		lines := activeLines(b, selectedLines(b, []editor.Selection{primary}))
		for _, l := range lines {
			if _, _, ok := parseQuotePrefix(b.Line(l)); !ok {
				return false
			}
		}
		return len(lines) > 0
	case formatBold:
		return inlineFormatActive(b, primary, "**")
	case formatItalic:
		return inlineFormatActive(b, primary, "*")
	case formatCode:
		return inlineFormatActive(b, primary, "`")
	case formatStrike:
		return inlineFormatActive(b, primary, "~~")
	}
	return false
}

// computeMobileFormat computes the atomic list of buffer edits and resulting
// selections for kind.
func computeMobileFormat(b *editor.Buffer, sels []editor.Selection, kind mobileFormatKind) ([]editor.Edit, []editor.Selection) {
	if len(sels) == 0 {
		sels = []editor.Selection{{}}
	}
	switch kind {
	case formatChecklist:
		return computeLineFormat(b, sels, formatChecklist)
	case formatHeading:
		return computeLineFormat(b, sels, formatHeading)
	case formatBullet:
		return computeLineFormat(b, sels, formatBullet)
	case formatQuote:
		return computeLineFormat(b, sels, formatQuote)
	case formatIndent:
		return computeLineFormat(b, sels, formatIndent)
	case formatOutdent:
		return computeLineFormat(b, sels, formatOutdent)
	case formatBold:
		return computeInlineFormat(b, sels, "**")
	case formatItalic:
		return computeInlineFormat(b, sels, "*")
	case formatCode:
		return computeInlineFormat(b, sels, "`")
	case formatStrike:
		return computeInlineFormat(b, sels, "~~")
	case formatLink:
		return computeLinkFormat(b, sels)
	}
	return nil, nil
}

func computeLineFormat(b *editor.Buffer, sels []editor.Selection, kind mobileFormatKind) ([]editor.Edit, []editor.Selection) {
	allLines := selectedLines(b, sels)
	targets := activeLines(b, allLines)
	if len(targets) == 0 {
		return nil, nil
	}
	var edits []editor.Edit
	switch kind {
	case formatChecklist:
		allTasks, allChecked := true, true
		for _, l := range targets {
			info, ok := parseTaskLine(b.Line(l))
			if !ok {
				allTasks = false
				allChecked = false
				break
			}
			if !info.checked {
				allChecked = false
			}
		}
		for _, l := range targets {
			line := b.Line(l)
			start := b.Offset(editor.Pos{Line: l})
			if allTasks {
				info, _ := parseTaskLine(line)
				next := "x"
				if allChecked {
					next = " "
				}
				if line[info.stateOffset:info.stateOffset+1] != next {
					edits = append(edits, editor.Edit{Start: start + info.stateOffset, End: start + info.stateOffset + 1, Text: next})
				}
				continue
			}
			if _, ok := parseTaskLine(line); ok {
				continue
			}
			if indentEnd, contentStart, marker, ok := parseBulletPrefix(line); ok {
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + contentStart, Text: string(marker) + " [ ] "})
			} else if indentEnd, contentStart, ok := parseOrderedPrefix(line); ok {
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + contentStart, Text: "- [ ] "})
			} else {
				indentEnd := lineIndentEnd(line)
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + indentEnd, Text: "- [ ] "})
			}
		}

	case formatHeading:
		// Cycle: plain -> # -> ## -> ### -> plain.
		commonLevel := -1
		for _, l := range targets {
			_, lvl, _, ok := parseHeadingPrefix(b.Line(l))
			if !ok {
				lvl = 0
			}
			if commonLevel == -1 {
				commonLevel = lvl
			} else if commonLevel != lvl {
				commonLevel = 0
				break
			}
		}
		nextLevel := 1
		if commonLevel == 1 || commonLevel == 2 {
			nextLevel = commonLevel + 1
		} else if commonLevel >= 3 {
			nextLevel = 0
		}
		prefix := ""
		if nextLevel > 0 {
			prefix = strings.Repeat("#", nextLevel) + " "
		}
		for _, l := range targets {
			line := b.Line(l)
			start := b.Offset(editor.Pos{Line: l})
			if indentEnd, _, contentStart, ok := parseHeadingPrefix(line); ok {
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + contentStart, Text: prefix})
			} else if prefix != "" {
				edits = append(edits, editor.Edit{Start: start, End: start, Text: prefix})
			}
		}

	case formatBullet:
		allBullets := true
		for _, l := range targets {
			if _, _, _, ok := parseBulletPrefix(b.Line(l)); !ok {
				allBullets = false
				break
			}
		}
		for _, l := range targets {
			line := b.Line(l)
			start := b.Offset(editor.Pos{Line: l})
			if allBullets {
				indentEnd, contentStart, _, _ := parseBulletPrefix(line)
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + contentStart, Text: ""})
				continue
			}
			if info, ok := parseTaskLine(line); ok {
				edits = append(edits, editor.Edit{Start: start + info.indentEnd, End: start + info.contentStart, Text: string(info.marker) + " "})
			} else if _, _, _, ok := parseBulletPrefix(line); ok {
				continue
			} else if indentEnd, contentStart, ok := parseOrderedPrefix(line); ok {
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + contentStart, Text: "- "})
			} else {
				indentEnd := lineIndentEnd(line)
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + indentEnd, Text: "- "})
			}
		}

	case formatQuote:
		allQuotes := true
		for _, l := range targets {
			if _, _, ok := parseQuotePrefix(b.Line(l)); !ok {
				allQuotes = false
				break
			}
		}
		for _, l := range targets {
			line := b.Line(l)
			start := b.Offset(editor.Pos{Line: l})
			if allQuotes {
				indentEnd, contentStart, _ := parseQuotePrefix(line)
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + contentStart, Text: ""})
			} else if _, _, ok := parseQuotePrefix(line); !ok {
				indentEnd := lineIndentEnd(line)
				edits = append(edits, editor.Edit{Start: start + indentEnd, End: start + indentEnd, Text: "> "})
			}
		}

	case formatIndent:
		for _, l := range targets {
			start := b.Offset(editor.Pos{Line: l})
			edits = append(edits, editor.Edit{Start: start, End: start, Text: "  "})
		}

	case formatOutdent:
		for _, l := range targets {
			line := b.Line(l)
			start := b.Offset(editor.Pos{Line: l})
			switch {
			case strings.HasPrefix(line, "  "):
				edits = append(edits, editor.Edit{Start: start, End: start + 2, Text: ""})
			case strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"):
				edits = append(edits, editor.Edit{Start: start, End: start + 1, Text: ""})
			}
		}
	}
	if len(edits) == 0 {
		return nil, nil
	}
	return edits, mapSelections(sels, edits)
}

func mapOffsetThroughEdits(off int, edits []editor.Edit) int {
	delta := 0
	for _, e := range edits {
		if off < e.Start {
			break
		}
		if off >= e.End {
			delta += len(e.Text) - (e.End - e.Start)
			continue
		}
		// Offset falls inside a replaced range: land at end of replacement.
		return e.Start + delta + len(e.Text)
	}
	return max(0, off+delta)
}

func mapSelections(sels []editor.Selection, edits []editor.Edit) []editor.Selection {
	out := make([]editor.Selection, len(sels))
	for i, sel := range sels {
		out[i] = editor.Selection{
			Anchor: mapOffsetThroughEdits(sel.Anchor, edits),
			Head:   mapOffsetThroughEdits(sel.Head, edits),
		}
	}
	return out
}

func countRun(s string, pos, dir int, ch byte) int {
	n := 0
	for pos >= 0 && pos < len(s) && s[pos] == ch {
		n++
		pos += dir
	}
	return n
}

func hasOpeningDelimBefore(s string, pos int, delim string) bool {
	d := len(delim)
	if pos < d || s[pos-d:pos] != delim {
		return false
	}
	switch delim {
	case "*":
		return countRun(s, pos-1, -1, '*')%2 == 1
	case "`":
		return countRun(s, pos-1, -1, '`') == 1
	}
	return true
}

func hasClosingDelimAfter(s string, pos int, delim string) bool {
	d := len(delim)
	if pos+d > len(s) || s[pos:pos+d] != delim {
		return false
	}
	switch delim {
	case "*":
		return countRun(s, pos, 1, '*')%2 == 1
	case "`":
		return countRun(s, pos, 1, '`') == 1
	}
	return true
}

func hasInnerDelim(s string, lo, hi int, delim string) bool {
	d := len(delim)
	if hi-lo < 2*d || s[lo:lo+d] != delim || s[hi-d:hi] != delim {
		return false
	}
	switch delim {
	case "*":
		return countRun(s, lo, 1, '*')%2 == 1 && countRun(s, hi-1, -1, '*')%2 == 1
	case "`":
		return countRun(s, lo, 1, '`') == 1 && countRun(s, hi-1, -1, '`') == 1
	}
	return true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' || r == '\'' || r == '’'
}

func wordBoundsAt(line string, col int) (int, int) {
	col = max(0, min(col, len(line)))
	start := col
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(line[:start])
		if !isWordRune(r) {
			break
		}
		start -= size
	}
	end := col
	for end < len(line) {
		r, size := utf8.DecodeRuneInString(line[end:])
		if !isWordRune(r) {
			break
		}
		end += size
	}
	return start, end
}

// enclosingInlineSpan finds the innermost delim...delim span on line containing
// col (including directly between empty delimiters).
func enclosingInlineSpan(line string, col int, delim string) (int, int, bool) {
	d := len(delim)
	if col >= d && col+d <= len(line) && hasOpeningDelimBefore(line, col, delim) && hasClosingDelimAfter(line, col, delim) {
		return col - d, col + d, true
	}
	// Scan line for matching pairs of delim.
	open := -1
	for i := 0; i+d <= len(line); {
		if line[i:i+d] == delim {
			// Check star/backtick run parity so ** doesn't match single *.
			valid := true
			step := d
			if delim == "*" {
				run := countRun(line, i, 1, '*')
				if run%2 == 0 {
					valid = false
					step = run
				} else if run > 1 {
					// e.g. ***: skip leading ** if opening, or match trailing *
					if open < 0 {
						i += run - 1
					}
				}
			} else if delim == "`" {
				run := countRun(line, i, 1, '`')
				if run != 1 {
					valid = false
					step = run
				}
			}
			if valid {
				if open < 0 {
					open = i
				} else {
					end := i + d
					if col >= open && col <= end {
						return open, end, true
					}
					open = -1
				}
			}
			i += step
			continue
		}
		_, size := utf8.DecodeRuneInString(line[i:])
		i += max(1, size)
	}
	return 0, 0, false
}

func inlineFormatActive(b *editor.Buffer, sel editor.Selection, delim string) bool {
	lo, hi := sel.Start(), sel.End()
	pos := b.Pos(lo)
	line := b.Line(pos.Line)
	lineStart := b.Offset(editor.Pos{Line: pos.Line})
	if lo == hi {
		_, _, ok := enclosingInlineSpan(line, pos.Col, delim)
		return ok
	}
	endPos := b.Pos(hi)
	if endPos.Line != pos.Line {
		if delim == "`" {
			text := b.Slice(lo, hi)
			if strings.HasPrefix(text, "```\n") && strings.HasSuffix(text, "\n```") {
				return true
			}
			if lo >= 4 && hi+4 <= b.Len() && b.Slice(lo-4, lo) == "```\n" && b.Slice(hi, hi+4) == "\n```" {
				return true
			}
		}
		return false
	}
	lLo, lHi := lo-lineStart, hi-lineStart
	tLo, tHi := trimOuterInlineSpace(line, lLo, lHi)
	if hasOpeningDelimBefore(line, lLo, delim) && hasClosingDelimAfter(line, lHi, delim) {
		return true
	}
	if hasInnerDelim(line, lLo, lHi, delim) {
		return true
	}
	if tLo < tHi && (hasOpeningDelimBefore(line, tLo, delim) && hasClosingDelimAfter(line, tHi, delim) || hasInnerDelim(line, tLo, tHi, delim)) {
		return true
	}
	return false
}

func trimOuterInlineSpace(s string, lo, hi int) (int, int) {
	tLo, tHi := lo, hi
	for tLo < tHi && (s[tLo] == ' ' || s[tLo] == '\t') {
		tLo++
	}
	for tHi > tLo && (s[tHi-1] == ' ' || s[tHi-1] == '\t') {
		tHi--
	}
	return tLo, tHi
}

func computeInlineFormat(b *editor.Buffer, sels []editor.Selection, delim string) ([]editor.Edit, []editor.Selection) {
	text := b.String()
	d := len(delim)
	var edits []editor.Edit
	outSels := make([]editor.Selection, len(sels))
	delta := 0

	emit := func(start, end int, repl string) {
		edits = append(edits, editor.Edit{Start: start, End: end, Text: repl})
		delta += len(repl) - (end - start)
	}
	makeSel := func(a, h int, reversed bool) editor.Selection {
		if reversed {
			return editor.Selection{Anchor: h, Head: a}
		}
		return editor.Selection{Anchor: a, Head: h}
	}

	for i, sel := range sels {
		lo, hi := sel.Start(), sel.End()
		rev := sel.Anchor > sel.Head

		if lo == hi {
			pos := b.Pos(lo)
			line := b.Line(pos.Line)
			lineStart := b.Offset(editor.Pos{Line: pos.Line})
			col := pos.Col

			// 1. Directly inside empty delimiters: remove them.
			if col >= d && col+d <= len(line) && hasOpeningDelimBefore(line, col, delim) && hasClosingDelimAfter(line, col, delim) {
				newCaret := lo - d + delta
				emit(lo-d, lo+d, "")
				outSels[i] = editor.Selection{Anchor: newCaret, Head: newCaret}
				continue
			}
			// 2. Inside an existing inline span on this line: unwrap it.
			if spanLo, spanHi, ok := enclosingInlineSpan(line, col, delim); ok {
				absLo, absHi := lineStart+spanLo, lineStart+spanHi
				newCaret := lo + delta
				if lo > absLo {
					newCaret -= min(d, lo-absLo)
				}
				if lo > absHi-d {
					newCaret -= min(d, lo-(absHi-d))
				}
				emit(absLo, absLo+d, "")
				emit(absHi-d, absHi, "")
				outSels[i] = editor.Selection{Anchor: newCaret, Head: newCaret}
				continue
			}
			// 3. On or touching a word: wrap that word.
			if wLo, wHi := wordBoundsAt(line, col); wLo < wHi {
				absLo, absHi := lineStart+wLo, lineStart+wHi
				newCaret := lo + delta + d
				emit(absLo, absLo, delim)
				emit(absHi, absHi, delim)
				outSels[i] = editor.Selection{Anchor: newCaret, Head: newCaret}
				continue
			}
			// 4. Empty / whitespace: insert paired delimiters with caret centered.
			newCaret := lo + delta + d
			emit(lo, lo, delim+delim)
			outSels[i] = editor.Selection{Anchor: newCaret, Head: newCaret}
			continue
		}

		// Multiline code selection uses fenced code block.
		if delim == "`" && strings.Contains(text[lo:hi], "\n") {
			selText := text[lo:hi]
			switch {
			case lo >= 4 && hi+4 <= len(text) && text[lo-4:lo] == "```\n" && text[hi:hi+4] == "\n```":
				newLo := lo - 4 + delta
				emit(lo-4, lo, "")
				emit(hi, hi+4, "")
				outSels[i] = makeSel(newLo, newLo+(hi-lo), rev)
			case strings.HasPrefix(selText, "```\n") && strings.HasSuffix(selText, "\n```") && len(selText) >= 8:
				newLo := lo + delta
				emit(lo, lo+4, "")
				emit(hi-4, hi, "")
				outSels[i] = makeSel(newLo, newLo+(hi-lo-8), rev)
			default:
				newLo := lo + delta + 4
				emit(lo, lo, "```\n")
				emit(hi, hi, "\n```")
				outSels[i] = makeSel(newLo, newLo+(hi-lo), rev)
			}
			continue
		}

		// Non-empty selection: check surrounding or inner delimiters first.
		tLo, tHi := trimOuterInlineSpace(text, lo, hi)
		if tLo == tHi {
			tLo, tHi = lo, hi
		}
		switch {
		case hasOpeningDelimBefore(text, lo, delim) && hasClosingDelimAfter(text, hi, delim):
			newLo := lo - d + delta
			emit(lo-d, lo, "")
			emit(hi, hi+d, "")
			outSels[i] = makeSel(newLo, newLo+(hi-lo), rev)
		case hasInnerDelim(text, lo, hi, delim):
			newLo := lo + delta
			emit(lo, lo+d, "")
			emit(hi-d, hi, "")
			outSels[i] = makeSel(newLo, newLo+(hi-lo-2*d), rev)
		case tLo != lo || tHi != hi:
			if hasOpeningDelimBefore(text, tLo, delim) && hasClosingDelimAfter(text, tHi, delim) {
				newLo := tLo - d + delta
				emit(tLo-d, tLo, "")
				emit(tHi, tHi+d, "")
				outSels[i] = makeSel(newLo, newLo+(tHi-tLo), rev)
			} else if hasInnerDelim(text, tLo, tHi, delim) {
				newLo := tLo + delta
				emit(tLo, tLo+d, "")
				emit(tHi-d, tHi, "")
				outSels[i] = makeSel(newLo, newLo+(tHi-tLo-2*d), rev)
			} else {
				newLo := tLo + delta + d
				emit(tLo, tLo, delim)
				emit(tHi, tHi, delim)
				outSels[i] = makeSel(newLo, newLo+(tHi-tLo), rev)
			}
		case strings.Contains(text[lo:hi], "\n\n"):
			// Wrap each non-blank line in multi-paragraph selections.
			segStart := lo
			firstNewLo := -1
			lastNewHi := -1
			for segStart <= hi {
				nl := strings.IndexByte(text[segStart:hi], '\n')
				segEnd := hi
				if nl >= 0 {
					segEnd = segStart + nl
				}
				lLo, lHi := trimOuterInlineSpace(text, segStart, segEnd)
				if lLo < lHi {
					if firstNewLo < 0 {
						firstNewLo = lLo + delta + d
					}
					emit(lLo, lLo, delim)
					emit(lHi, lHi, delim)
					lastNewHi = lHi + delta - d
				}
				if nl < 0 {
					break
				}
				segStart = segEnd + 1
			}
			if firstNewLo >= 0 {
				outSels[i] = makeSel(firstNewLo, lastNewHi, rev)
			} else {
				outSels[i] = editor.Selection{Anchor: lo + delta, Head: hi + delta}
			}
		default:
			newLo := lo + delta + d
			emit(lo, lo, delim)
			emit(hi, hi, delim)
			outSels[i] = makeSel(newLo, newLo+(hi-lo), rev)
		}
	}
	return edits, outSels
}

func computeLinkFormat(b *editor.Buffer, sels []editor.Selection) ([]editor.Edit, []editor.Selection) {
	text := b.String()
	var edits []editor.Edit
	outSels := make([]editor.Selection, len(sels))
	delta := 0

	for i, sel := range sels {
		lo, hi := sel.Start(), sel.End()
		if lo == hi {
			pos := b.Pos(lo)
			line := b.Line(pos.Line)
			lineStart := b.Offset(editor.Pos{Line: pos.Line})
			if wLo, wHi := wordBoundsAt(line, pos.Col); wLo < wHi {
				absLo, absHi := lineStart+wLo, lineStart+wHi
				word := text[absLo:absHi]
				repl := "[" + word + "](url)"
				edits = append(edits, editor.Edit{Start: absLo, End: absHi, Text: repl})
				urlStart := absLo + delta + 1 + len(word) + 2
				delta += len(repl) - (absHi - absLo)
				outSels[i] = editor.Selection{Anchor: urlStart, Head: urlStart + 3}
				continue
			}
			repl := "[](url)"
			edits = append(edits, editor.Edit{Start: lo, End: lo, Text: repl})
			caret := lo + delta + 1
			delta += len(repl)
			outSels[i] = editor.Selection{Anchor: caret, Head: caret}
			continue
		}
		chosen := text[lo:hi]
		if strings.HasPrefix(chosen, "http://") || strings.HasPrefix(chosen, "https://") {
			repl := "[](" + chosen + ")"
			edits = append(edits, editor.Edit{Start: lo, End: hi, Text: repl})
			caret := lo + delta + 1
			delta += len(repl) - (hi - lo)
			outSels[i] = editor.Selection{Anchor: caret, Head: caret}
			continue
		}
		repl := "[" + chosen + "](url)"
		edits = append(edits, editor.Edit{Start: lo, End: hi, Text: repl})
		urlStart := lo + delta + 1 + len(chosen) + 2
		delta += len(repl) - (hi - lo)
		outSels[i] = editor.Selection{Anchor: urlStart, Head: urlStart + 3}
	}
	return edits, outSels
}
