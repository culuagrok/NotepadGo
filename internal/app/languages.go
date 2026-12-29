package app

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

// The languages of Windows scripts, which MyGo doesn't know: PowerShell,
// Batch, INI and AutoHotkey, by their files' extensions.
var scriptLanguages = func() map[string]*editor.Language {
	brackets := func(pairs ...string) []editor.BracketPair {
		var out []editor.BracketPair
		for _, p := range pairs {
			out = append(out, editor.BracketPair{Open: p[:1], Close: p[1:]})
		}
		return out
	}
	closing := func(pairs []editor.BracketPair, quotes ...string) []editor.BracketPair {
		out := append([]editor.BracketPair{}, pairs...)
		for _, q := range quotes {
			out = append(out, editor.BracketPair{Open: q, Close: q, NotIn: []editor.TokenKind{editor.TokenString, editor.TokenComment}})
		}
		return out
	}
	all, round, square := brackets("()", "[]", "{}"), brackets("()"), brackets("[]")
	out := map[string]*editor.Language{}
	for _, l := range []*editor.Language{
		{
			Name: "PowerShell", Extensions: []string{".ps1", ".psm1", ".psd1"},
			LineComment: "#", BlockComment: [2]string{"<#", "#>"}, WordChars: "-",
			Brackets: all, AutoClose: closing(all, "\"", "'"), TabSize: 4,
			Tokenizer: editor.TokenizerFunc(tokenizePowerShell),
		},
		{
			Name: "Batch", Extensions: []string{".bat", ".cmd"}, LineComment: "REM",
			Brackets: round, AutoClose: closing(round, "\""), TabSize: 4,
			Tokenizer: editor.TokenizerFunc(tokenizeBatch),
		},
		{
			Name: "INI", Extensions: []string{".ini", ".inf"}, LineComment: ";",
			Brackets: square, AutoClose: closing(square, "\""), TabSize: 4,
			Tokenizer: editor.TokenizerFunc(tokenizeINI),
		},
		{
			Name: "AutoHotkey", Extensions: []string{".ahk", ".ahk1", ".ahk2", ".ah2"},
			LineComment: ";", BlockComment: [2]string{"/*", "*/"},
			Brackets: all, AutoClose: closing(all, "\""), TabSize: 4,
			Tokenizer: editor.TokenizerFunc(tokenizeAHK),
		},
	} {
		for _, e := range l.Extensions {
			out[e] = l
		}
	}
	return out
}()

// scriptLanguage returns the language of a Windows script or INI file by
// its name, or nil.
func scriptLanguage(path string) *editor.Language {
	return scriptLanguages[strings.ToLower(filepath.Ext(path))]
}

// lineScan is a line being split into tokens, up to i.
type lineScan struct {
	line string
	i    int
	toks []editor.Token
}

// to ends a token of kind k at end.
func (s *lineScan) to(end int, k editor.TokenKind) {
	end = min(end, len(s.line))
	if end <= s.i {
		return
	}
	if n := len(s.toks); s.i > 0 && n > 0 && s.toks[n-1].Kind == k {
		s.toks[n-1].End = end
	} else {
		s.toks = append(s.toks, editor.Token{End: end, Kind: k})
	}
	s.i = end
}

// at returns the byte at i, or 0 outside the line.
func (s *lineScan) at(i int) byte {
	if i < 0 || i >= len(s.line) {
		return 0
	}
	return s.line[i]
}

// has reports whether the rest of the line starts with p.
func (s *lineScan) has(p string) bool { return strings.HasPrefix(s.line[s.i:], p) }

// skip returns where the bytes from i that ok accepts end.
func (s *lineScan) skip(i int, ok func(byte) bool) int {
	for i < len(s.line) && ok(s.line[i]) {
		i++
	}
	return i
}

// next returns the first byte from i that isn't a space, or 0.
func (s *lineScan) next(i int) byte { return s.at(s.skip(i, isSpace)) }

// char returns where the character at i ends.
func (s *lineScan) char(i int) int {
	if i >= len(s.line) {
		return len(s.line)
	}
	_, n := utf8.DecodeRuneInString(s.line[i:])
	return i + n
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\f' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c >= utf8.RuneSelf
}
func isWord(c byte) bool { return isLetter(c) || isDigit(c) }

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(s) {
		m[w] = true
	}
	return m
}

var numberWord = regexp.MustCompile(`(?i)^(0x[0-9a-f]+|[0-9]+(\.[0-9]+)?(e[0-9]+)?)(u?[lsy]|[und])?([kmgtp]b)?$`)

// number returns where the number at i ends, or i when none is there.
func (s *lineScan) number(i int) int {
	if !isDigit(s.at(i)) || isWord(s.at(i-1)) {
		return i
	}
	j := i
	for j < len(s.line) && (isWord(s.line[j]) || s.line[j] == '.' && isDigit(s.at(j+1))) {
		j++
	}
	if numberWord.MatchString(s.line[i:j]) {
		return j
	}
	return i
}
