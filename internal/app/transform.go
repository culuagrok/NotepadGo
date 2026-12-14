package app

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
)

var transformations = []struct {
	id, name, aliases string
	apply             func(string) string
}{
	{"narrow", "Full Height → Half Height (F)", "fullwidth halfwidth 全角 半角", narrowAll},
	{"wideKatakana", "Half Height + Hiragana → Full/Katakana (Z)", "fullwidth katakana 全角 カタカナ", widenKatakana},
	{"wideHiragana", "Half Height + Katakana → Full/Hiragana (N)", "fullwidth hiragana 全角 ひらがな", widenHiragana},
	{"narrowLatin", "Full Alphabetic → Half Alphabetic (A)", "alphanumeric ascii 全角英数 半角英数", func(s string) string { return strings.Map(narrowLatin, s) }},
	{"wideLatin", "Half Alphabetic → Full Alphabetic (M)", "alphanumeric ascii 半角英数 全角英数", func(s string) string { return strings.Map(wideLatin, s) }},
	{"narrowKana", "Full Katakana → Half Katakana (J)", "全角カタカナ 半角カタカナ", func(s string) string { return narrowKana(s, false) }},
	{"wideKana", "Half Height Katakana → Full Katakana (K)", "半角カタカナ 全角カタカナ", func(s string) string { return wideKana(s, false, false) }},
	{"wideKanaHiragana", "Half Katakana → Full Hiragana (H)", "半角カタカナ 全角ひらがな", func(s string) string { return wideKana(s, true, false) }},
	{"tabsToSpaces", "Tabs → Spaces", "expand tabs", func(s string) string { return tabStops(s, false) }},
	{"spacesToTabs", "Spaces → Tabs", "compress spaces", func(s string) string { return tabStops(s, true) }},
}

// Transform only nonempty ranges, using original byte offsets. One buffer
// transaction keeps every replacement together for undo and redo.
func (n *note) transform(fn func(string) string) {
	n.rewrite(func(s string) (string, error) { return fn(s), nil }, nil)
}

func (n *note) rewrite(fn func(string) (string, error), validate func(string) error) error {
	text := n.code.Buffer.String()
	sels := n.code.Selections()
	var edits []editor.Edit
	selected := false
	delta := 0
	for i, s := range sels {
		lo, hi := s.Start(), s.End()
		if s.Empty() {
			sels[i] = editor.Selection{Anchor: lo + delta, Head: lo + delta}
			continue
		}
		selected = true
		part, err := fn(text[lo:hi])
		if err != nil {
			return err
		}
		if part != text[lo:hi] {
			edits = append(edits, editor.Edit{Start: lo, End: hi, Text: part})
		}
		start, end := lo+delta, lo+delta+len(part)
		delta += len(part) - (hi - lo)
		if s.Anchor > s.Head {
			start, end = end, start
		}
		sels[i] = editor.Selection{Anchor: start, Head: end}
	}
	if !selected {
		out, err := fn(text)
		if err != nil {
			return err
		}
		if out != text {
			edits = append(edits, editor.Edit{End: len(text), Text: out})
		}
	}
	if validate != nil && len(edits) == 0 {
		return validate(text)
	}
	if validate != nil {
		var b strings.Builder
		start := 0
		for _, e := range edits {
			b.WriteString(text[start:e.Start])
			b.WriteString(e.Text)
			start = e.End
		}
		b.WriteString(text[start:])
		if err := validate(b.String()); err != nil {
			return err
		}
	}
	if len(edits) == 0 {
		return nil
	}
	n.code.Buffer.Edit(edits...)
	if selected {
		n.code.SetSelections(sels...)
	}
	n.syncText()
	return nil
}

func narrowLatin(r rune) rune {
	switch {
	case r == '　':
		return ' '
	case r >= '！' && r <= '～':
		return r - '！' + '!'
	case r == '￥':
		return '¥'
	}
	return r
}

func wideLatin(r rune) rune {
	switch {
	case r == ' ':
		return '　'
	case r >= '!' && r <= '~':
		return r - '!' + '！'
	case r == '¥':
		return '￥'
	}
	return r
}

func katakana(r rune) rune {
	if r >= 'ぁ' && r <= 'ゖ' || r == 'ゝ' || r == 'ゞ' {
		return r + 0x60
	}
	return r
}

func hiragana(r rune) rune {
	if r >= 'ァ' && r <= 'ヶ' || r == 'ヽ' || r == 'ヾ' {
		return r - 0x60
	}
	return r
}

func narrowAll(s string) string     { return narrowKana(s, true) }
func widenKatakana(s string) string { return wideKana(s, false, true) }
func widenHiragana(s string) string { return wideKana(s, true, true) }

// Decompose only kana. Normalizing the entire string would also change
// unrelated text such as accented Latin letters and compatibility symbols.
func narrowKana(s string, all bool) string {
	var out strings.Builder
	prevKana := false
	for _, r := range s {
		if all {
			r = katakana(narrowLatin(r))
		}
		kana := r >= 'ァ' && r <= 'ヺ'
		switch {
		case kana, strings.ContainsRune("。「」、・", r), r == 'ー' && (all || prevKana), r == '\u3099' || r == '\u309a':
			for _, v := range norm.NFD.String(string(r)) {
				if n := width.LookupRune(v).Narrow(); n != 0 {
					v = n
				}
				out.WriteRune(v)
			}
		case all && r == '゛':
			out.WriteRune('ﾞ')
		case all && r == '゜':
			out.WriteRune('ﾟ')
		default:
			out.WriteRune(r)
		}
		prevKana = kana
	}
	return out.String()
}

func wideKana(s string, hira, all bool) string {
	var out strings.Builder
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		s = s[n:]
		if r >= '｡' && r <= 'ﾟ' {
			r = width.LookupRune(r).Wide()
			if next, k := utf8.DecodeRuneInString(s); next == 'ﾞ' || next == 'ﾟ' {
				pair := norm.NFC.String(string(r) + string(width.LookupRune(next).Wide()))
				if c, size := utf8.DecodeRuneInString(pair); size == len(pair) {
					r = c
					s = s[k:]
				}
			}
			if r == '\u3099' || r == '\u309a' {
				r += 2
			}
			if hira {
				r = hiragana(r)
			}
		} else if all {
			r = wideLatin(r)
			if hira {
				r = hiragana(r)
			} else {
				r = katakana(r)
			}
		}
		out.WriteRune(r)
	}
	return out.String()
}

// Preserve visual columns at four-column stops, including wide CJK text.
func tabStops(s string, compress bool) string {
	return tabStopsAt(s, compress, 4)
}
func tabStopsAt(s string, compress bool, widthN int) string {
	spaces := strings.Repeat(" ", widthN)
	var b strings.Builder
	col := 0
	for len(s) > 0 {
		step := widthN - col%widthN
		if compress && step > 1 && strings.HasPrefix(s, spaces[:step]) {
			b.WriteByte('\t')
			col += step
			s = s[step:]
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		s = s[n:]
		switch r {
		case '\n':
			col = 0
		case '\t':
			col += step
			if !compress {
				b.WriteString(spaces[:step])
				continue
			}
		default:
			col++
			if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
				col++
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}
