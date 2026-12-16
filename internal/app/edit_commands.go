package app

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"golang.org/x/text/width"
)

// The commands of Sublime Text's Edit and Selection menus that the editor
// lacks, by Sublime's names, in the command palette (Ctrl+Shift+P) only:
// Permute Lines · Shuffle, Permute Selections, Swap Case, Wrap Paragraph,
// Invert Selection, Expand Selection to Paragraph and to Indentation, and
// Paste and Indent. Each is one step of undo.

// wrapWidths are the widths Edit > Wrap offers in Sublime Text.
var wrapWidths = []int{70, 78, 80, 100, 120}

// editCommands adds them to the palette's actions a, c reading the
// clipboard for Paste and Indent.
func (w *workspace) editCommands(a *actions, c *ui.Context) {
	on := func(fn func(n *note)) func() {
		return func() {
			if n := w.active(); n != nil {
				fn(n)
			}
		}
	}
	none := ui.KeyShortcut{}
	a.add("edit.shuffleLines", "Permute Lines · Shuffle", "Edit · Lines, or all of them", "random shuffle lines permute", none, on((*note).shuffleLines))
	for _, p := range []struct {
		id, name, keywords string
		op                 permutation
	}{
		{"sort", "Sort", "case insensitive", sortSels},
		{"sortCase", "Sort (Case Sensitive)", "", sortSelsCase},
		{"reverse", "Reverse", "", reverseSels},
		{"unique", "Unique", "dedupe duplicate", uniqueSels},
		{"shuffle", "Shuffle", "random", shuffleSels},
	} {
		a.add("edit.permute."+p.id, "Permute Selections · "+p.name, "Edit · Multiple selections", "permute selections multiple cursors "+p.keywords, none,
			on(func(n *note) { n.permuteSelections(p.op) }))
	}
	a.add("edit.swapCase", "Convert Case · Swap Case", "Edit · Selection, or the word", "invert toggle case upper lower", none, on((*note).swapCase))
	for _, wd := range wrapWidths {
		a.add("edit.wrap"+strconv.Itoa(wd), "Wrap Paragraph at "+strconv.Itoa(wd)+" Characters", "Edit · Wrap", "hard wrap reflow fill paragraph columns", none,
			on(func(n *note) { n.wrapParagraphs(wd) }))
	}
	a.add("edit.invertSelection", "Invert Selection", "Selection", "selection invert", none, on((*note).invertSelection))
	a.add("edit.selectParagraph", "Expand Selection to Paragraph", "Selection", "selection expand paragraph", none, on((*note).selectParagraphs))
	a.add("edit.selectIndentation", "Expand Selection to Indentation", "Selection", "selection expand indentation block", none, on((*note).selectIndentation))
	a.add("edit.pasteAndIndent", "Paste and Indent", "Edit", "paste reindent indentation", none, on(func(n *note) { n.pasteAndIndent(c.Clipboard().Text()) }))
}

// shuffle reorders n elements at random, swapping with swap; tests make
// it predictable.
var shuffle = func(n int, swap func(i, j int)) { rand.Shuffle(n, swap) }

// ---- Lines ----

// lines are the start offsets of the lines of a text.
type lines struct {
	text   string
	starts []int
}

func linesOf(text string) lines {
	l := lines{text: text, starts: []int{0}}
	for at := 0; ; {
		i := strings.IndexByte(text[at:], '\n')
		if i < 0 {
			break
		}
		at += i + 1
		l.starts = append(l.starts, at)
	}
	return l
}

func (l lines) count() int { return len(l.starts) }

// of returns the line of offset at.
func (l lines) of(at int) int {
	i, found := slices.BinarySearch(l.starts, at)
	if found {
		return i
	}
	return i - 1
}

func (l lines) start(i int) int { return l.starts[i] }

// end is where line i ends, before its newline.
func (l lines) end(i int) int {
	if i+1 < len(l.starts) {
		return l.starts[i+1] - 1
	}
	return len(l.text)
}

func (l lines) line(i int) string { return l.text[l.start(i):l.end(i)] }

func (l lines) blank(i int) bool { return strings.TrimSpace(l.line(i)) == "" }

// span is lines first to last, of a selection.
type span struct{ first, last int }

// selSpans returns the lines of the selections, merged where they touch,
// in order: a selection ending at the start of a line leaves that line
// out.
func (l lines) selSpans(sels []editor.Selection) []span {
	var out []span
	for _, s := range sortedSels(sels) {
		first, last := l.of(s.Start()), l.of(s.End())
		if last > first && s.End() == l.start(last) {
			last--
		}
		if k := len(out); k > 0 && first <= out[k-1].last+1 {
			out[k-1].last = max(out[k-1].last, last)
			continue
		}
		out = append(out, span{first, last})
	}
	return out
}

func sortedSels(sels []editor.Selection) []editor.Selection {
	sels = slices.Clone(sels)
	slices.SortFunc(sels, func(a, b editor.Selection) int { return a.Start() - b.Start() })
	return sels
}

// apply makes edits, in order and apart, one step of undo, then selects
// sels when not nil.
func (n *note) apply(edits []editor.Edit, sels []editor.Selection) {
	if len(edits) == 0 {
		if sels != nil {
			n.code.SetSelections(sels...)
		}
		return
	}
	n.code.Buffer.Edit(edits...)
	if sels != nil {
		n.code.SetSelections(sels...)
	}
	n.syncText()
}

// shuffleLines puts the lines of the selections in a random order, as
// Sublime Text's Permute Lines · Shuffle: with no lines selected, every
// line of the document. The selections keep their places.
func (n *note) shuffleLines() {
	l := linesOf(n.code.Buffer.String())
	sels := n.code.Selections()
	spans := l.selSpans(sels)
	if len(spans) == 1 && spans[0].first == spans[0].last {
		spans = []span{{0, l.count() - 1}}
	}
	var edits []editor.Edit
	for _, sp := range spans {
		a, z := l.start(sp.first), l.end(sp.last)
		ls := strings.Split(l.text[a:z], "\n")
		shuffle(len(ls), func(i, j int) { ls[i], ls[j] = ls[j], ls[i] })
		if t := strings.Join(ls, "\n"); t != l.text[a:z] {
			edits = append(edits, editor.Edit{Start: a, End: z, Text: t})
		}
	}
	n.apply(edits, sels) // the lines are as long as they were
}

// ---- Selections ----

// permutation reorders the texts of selections, as Sublime Text's
// Permute Selections; a shorter result empties the selections after it.
type permutation func(texts []string) []string

func sortSels(t []string) []string {
	slices.SortStableFunc(t, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return t
}

func sortSelsCase(t []string) []string { slices.Sort(t); return t }

func reverseSels(t []string) []string { slices.Reverse(t); return t }

func uniqueSels(t []string) []string {
	seen := map[string]bool{}
	return slices.DeleteFunc(t, func(s string) bool {
		if seen[s] {
			return true
		}
		seen[s] = true
		return false
	})
}

func shuffleSels(t []string) []string {
	shuffle(len(t), func(i, j int) { t[i], t[j] = t[j], t[i] })
	return t
}

// permuteSelections reorders the texts of the selections, in the order
// they come in the document, each selection selecting the text it gets.
func (n *note) permuteSelections(op permutation) {
	text := n.code.Buffer.String()
	sels := sortedSels(n.code.Selections())
	if len(sels) < 2 {
		return
	}
	texts := make([]string, len(sels))
	for i, s := range sels {
		texts[i] = text[s.Start():s.End()]
	}
	out := op(slices.Clone(texts))
	n.replaceSels(sels, func(i int) string {
		if i < len(out) {
			return out[i]
		}
		return ""
	})
}

// replaceSels replaces the text of each selection of sels, in order, by
// with(i), and selects what came in its place.
func (n *note) replaceSels(sels []editor.Selection, with func(i int) string) {
	text := n.code.Buffer.String()
	var edits []editor.Edit
	out := make([]editor.Selection, len(sels))
	delta := 0
	for i, s := range sels {
		lo, hi := s.Start(), s.End()
		t := with(i)
		if t != text[lo:hi] {
			edits = append(edits, editor.Edit{Start: lo, End: hi, Text: t})
		}
		a, z := lo+delta, lo+delta+len(t)
		if s.Anchor > s.Head {
			a, z = z, a
		}
		out[i] = editor.Selection{Anchor: a, Head: z}
		delta += len(t) - (hi - lo)
	}
	n.apply(edits, out)
}

// swapCase swaps upper and lower case in each selection, or in the word
// at a caret, as Sublime Text's Convert Case · Swap Case.
func (n *note) swapCase() {
	text := n.code.Buffer.String()
	sels := sortedSels(n.code.Selections())
	for i, s := range sels {
		if s.Empty() {
			a, z := wordAround(text, s.Head)
			sels[i] = editor.Selection{Anchor: a, Head: z}
		}
	}
	sels = mergeSelections(sels)
	n.replaceSels(sels, func(i int) string {
		return strings.Map(func(r rune) rune {
			switch {
			case unicode.IsUpper(r):
				return unicode.ToLower(r)
			case unicode.IsLower(r):
				return unicode.ToUpper(r)
			}
			return r
		}, text[sels[i].Start():sels[i].End()])
	})
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}

// wordAround returns the word at offset at: an empty range off words.
func wordAround(text string, at int) (int, int) {
	a, z := at, at
	for a > 0 {
		r, k := utf8.DecodeLastRuneInString(text[:a])
		if !isWordRune(r) {
			break
		}
		a -= k
	}
	for z < len(text) {
		r, k := utf8.DecodeRuneInString(text[z:])
		if !isWordRune(r) {
			break
		}
		z += k
	}
	return a, z
}

// mergeSelections merges sorted selections that overlap.
func mergeSelections(sels []editor.Selection) []editor.Selection {
	var out []editor.Selection
	for _, s := range sels {
		if k := len(out); k > 0 && s.Start() < out[k-1].End() || k > 0 && s.Start() == out[k-1].Start() {
			if s.End() > out[k-1].End() {
				out[k-1] = editor.Selection{Anchor: out[k-1].Start(), Head: s.End()}
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// invertSelection selects what the selections leave out, as Sublime
// Text's Selection > Invert Selection: with carets alone, the text
// between them.
func (n *note) invertSelection() {
	size := len(n.code.Buffer.String())
	var out []editor.Selection
	at := 0
	for _, s := range sortedSels(n.code.Selections()) {
		if s.Start() > at {
			out = append(out, editor.Selection{Anchor: at, Head: s.Start()})
		}
		at = max(at, s.End())
	}
	if at < size {
		out = append(out, editor.Selection{Anchor: at, Head: size})
	}
	if len(out) == 0 {
		out = []editor.Selection{{Anchor: size, Head: size}} // all was selected
	}
	n.code.SetSelections(out...)
}

// selectParagraphs expands each selection to the paragraphs it touches,
// their lines between blank ones, with the newline after the last, as
// Sublime Text's Expand Selection to Paragraph. A caret on a blank line
// stays.
func (n *note) selectParagraphs() {
	l := linesOf(n.code.Buffer.String())
	var out []editor.Selection
	for _, s := range n.code.Selections() {
		first, last := l.of(s.Start()), l.of(s.End())
		if first == last && l.blank(first) {
			out = append(out, s)
			continue
		}
		for first > 0 && !l.blank(first-1) && !l.blank(first) {
			first--
		}
		for first < last && l.blank(first) {
			first++
		}
		for last+1 < l.count() && !l.blank(last+1) && !l.blank(last) {
			last++
		}
		end := l.end(last)
		if last+1 < l.count() {
			end = l.start(last + 1)
		}
		out = append(out, editor.Selection{Anchor: l.start(first), Head: end})
	}
	n.code.SetSelections(mergeSelections(sortedSels(out))...)
}

// indentWidth is the width of the indentation of line, a tab to the next
// stop of 4.
func indentWidth(line string) int {
	w := 0
	for _, r := range line {
		switch r {
		case ' ':
			w++
		case '\t':
			w += 4 - w%4
		default:
			return w
		}
	}
	return w
}

// selectIndentation expands each selection to the lines around it
// indented as much as its first line or more, blank lines within, as
// Sublime Text's Expand Selection to Indentation.
func (n *note) selectIndentation() {
	l := linesOf(n.code.Buffer.String())
	var out []editor.Selection
	prevFirst, prevLast, prevLevel := -1, -1, 0
	for _, s := range sortedSels(n.code.Selections()) {
		first, last := l.of(s.Start()), l.of(s.End())
		for first < last && l.blank(first) {
			first++
		}
		if l.blank(first) {
			out = append(out, s)
			continue
		}
		level := indentWidth(l.line(first))
		if prevLast >= 0 && first >= prevFirst && last <= prevLast && level >= prevLevel {
			continue
		}
		in := func(i int) bool { return l.blank(i) || indentWidth(l.line(i)) >= level }
		for first > 0 && in(first-1) {
			first--
		}
		for last+1 < l.count() && in(last+1) {
			last++
		}
		for first < last && l.blank(first) {
			first++
		}
		for last > first && l.blank(last) {
			last--
		}
		if last > prevLast || (first <= prevFirst && last >= prevLast) {
			prevFirst, prevLast, prevLevel = first, last, level
		}
		out = append(out, editor.Selection{Anchor: l.start(first), Head: l.end(last)})
	}
	n.code.SetSelections(mergeSelections(sortedSels(out))...)
}

// ---- Wrap ----

// wrapParagraphs wraps the paragraphs the selections touch at width
// columns, as Sublime Text's Wrap Paragraph at N Characters: their words
// fill lines up to width, a wide character taking two columns, and a
// word longer than that stands alone. Lines keep the indentation and the
// quote marks (> ) of the paragraph's first line, and the lines after a
// list item's first align under its text.
func (n *note) wrapParagraphs(width int) {
	l := linesOf(n.code.Buffer.String())
	var merged []span
	for _, s := range sortedSels(n.code.Selections()) {
		first, last := l.of(s.Start()), l.of(s.End())
		if last > first && s.End() == l.start(last) {
			last--
		}
		if k := len(merged); k > 0 && last <= merged[k-1].last {
			continue
		}
		if k := len(merged); k > 0 && first <= merged[k-1].last {
			for last+1 < l.count() && !l.blank(last+1) && !l.blank(last) {
				last++
			}
			merged[k-1].last = max(merged[k-1].last, last)
			continue
		}
		for first > 0 && !l.blank(first-1) && !l.blank(first) {
			first--
		}
		for last+1 < l.count() && !l.blank(last+1) && !l.blank(last) {
			last++
		}
		if k := len(merged); k > 0 && first <= merged[k-1].last {
			merged[k-1].last = max(merged[k-1].last, last)
			continue
		}
		merged = append(merged, span{first, last})
	}
	var edits []editor.Edit
	for _, sp := range merged {
		// Each paragraph of the span, between blank lines, wraps alone.
		for i := sp.first; i <= sp.last; {
			if l.blank(i) {
				i++
				continue
			}
			j := i
			for j+1 <= sp.last && !l.blank(j+1) {
				j++
			}
			a, z := l.start(i), l.end(j)
			if t := wrapText(l.text[a:z], width); t != l.text[a:z] {
				edits = append(edits, editor.Edit{Start: a, End: z, Text: t})
			}
			i = j + 1
		}
	}
	if len(edits) == 0 {
		return
	}
	n.code.Buffer.Edit(edits...)
	at := edits[len(edits)-1]
	end := at.Start + len(at.Text)
	for _, e := range edits[:len(edits)-1] {
		end += len(e.Text) - (e.End - e.Start)
	}
	n.code.SetSelections(editor.Selection{Anchor: end, Head: end})
	n.syncText()
}

// wrapText fills the paragraph p's words into lines width columns wide.
func wrapText(p string, width int) string {
	ls := strings.Split(p, "\n")
	first, rest := linePrefix(ls[0])
	var words []string
	for k, line := range ls {
		if k == 0 {
			line = line[len(first):]
		} else {
			line = strings.TrimLeft(line, " \t")
			// The quote marks of the lines after the first are the first's.
			if strings.Contains(first, ">") {
				line = strings.TrimLeft(line, "> \t")
			}
		}
		words = append(words, strings.Fields(line)...)
	}
	if len(words) == 0 {
		return p
	}
	var b strings.Builder
	b.Grow(len(p))
	restCol := columns(rest)
	col := columns(first)
	b.WriteString(first)
	lineEmpty := true
	for _, word := range words {
		wd := columns(word)
		if !lineEmpty && col+1+wd > width {
			b.WriteByte('\n')
			b.WriteString(rest)
			col = restCol
			lineEmpty = true
		}
		if !lineEmpty {
			b.WriteByte(' ')
			col++
		}
		b.WriteString(word)
		col += wd
		lineEmpty = false
	}
	return b.String()
}

// linePrefix returns what starts the first line of a paragraph, kept as
// it wraps, its indentation, quote marks and list marker, and what starts
// the lines after it: the same without the marker, as spaces as wide.
func linePrefix(line string) (first, rest string) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t' || line[i] == '>') {
		i++
	}
	first = line[:i]
	rest = first
	m := line[i:]
	marker := 0
	switch {
	case strings.HasPrefix(m, "- [ ] "), strings.HasPrefix(m, "- [x] "), strings.HasPrefix(m, "- [X] "):
		marker = 6
	case len(m) > 1 && strings.ContainsRune("-*+", rune(m[0])) && m[1] == ' ':
		marker = 2
	default:
		k := 0
		for k < len(m) && m[k] >= '0' && m[k] <= '9' {
			k++
		}
		if k > 0 && k+1 < len(m) && (m[k] == '.' || m[k] == ')') && m[k+1] == ' ' {
			marker = k + 2
		}
	}
	first += m[:marker]
	rest += strings.Repeat(" ", marker)
	return first, rest
}

// columns is how many columns s takes, a wide character two.
func columns(s string) int {
	c := 0
	for _, r := range s {
		c++
		if r >= utf8.RuneSelf {
			if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
				c++
			}
		}
	}
	return c
}

// ---- Paste and Indent ----

// pasteAndIndent pastes text at each selection, as Sublime Text's Paste
// and Indent: its lines after the first lose the indentation they have
// in common and take that of the line they go to, keeping their own
// relative to each other.
func (n *note) pasteAndIndent(text string) {
	if text == "" {
		return
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	l := linesOf(n.code.Buffer.String())
	ls := strings.Split(text, "\n")
	common := ""
	commonSet := false
	for _, line := range ls[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		ind := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		if !commonSet {
			common, commonSet = ind, true
			continue
		}
		k := 0
		for k < len(common) && k < len(ind) && common[k] == ind[k] {
			k++
		}
		common = common[:k]
	}
	sels := sortedSels(n.code.Selections())
	n.replaceSels(sels, func(i int) string {
		s := sels[i]
		line := l.of(s.Start())
		lead := l.line(line)
		target := lead[:len(lead)-len(strings.TrimLeft(lead, " \t"))]
		if at := s.Start() - l.start(line); at < len(target) {
			target = target[:at]
		}
		// The first line goes where the caret is, its own indentation
		// left out: the line it goes to has one already.
		out := make([]string, len(ls))
		out[0] = strings.TrimLeft(ls[0], " \t")
		for k, line := range ls[1:] {
			if strings.TrimSpace(line) == "" {
				out[k+1] = ""
				continue
			}
			out[k+1] = target + strings.TrimPrefix(line, common)
		}
		return strings.Join(out, "\n")
	})
	// The carets go after what was pasted.
	cur := n.code.Selections()
	for i, s := range cur {
		cur[i] = editor.Selection{Anchor: s.End(), Head: s.End()}
	}
	n.code.SetSelections(cur...)
}
