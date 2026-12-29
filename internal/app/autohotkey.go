package app

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

var (
	// ahkStarts are keywords where a statement starts, ahkKeywords
	// anywhere.
	ahkStarts   = wordSet("break case catch class continue default finally gosub goto loop switch throw try until")
	ahkKeywords = wordSet("and as contains else extends for global if in is local new not or return static super this while")
	ahkValues   = wordSet("true false unset")

	// ahkHotkey matches ^!s::, ~LButton & a:: and F1 up::.
	ahkHotkey = regexp.MustCompile(`^[#!^+<>*~$]*([\w\x{80}-\x{10ffff}]+|[^\s\w])(\s+&\s+~?([\w\x{80}-\x{10ffff}]+|[^\s\w]))?(\s+[Uu][Pp])?::`)
	// ahkHotstring matches :options:text::, with the options.
	ahkHotstring = regexp.MustCompile(`^:([\w*? -]*):.+?::`)
	ahkDeref     = regexp.MustCompile(`^%[\w#@$\x{80}-\x{10ffff}]+%`)
)

// AutoHotkey's state: what the line before left open in the low byte, and
// the quote of an open string in the next.
const (
	ahkComment = iota + 1
	ahkSection // a continuation section, text between ( and ) lines
	ahkQuote   // a string, which only a section goes on with
)

type ahkScan struct {
	lineScan
	start bool // a statement may start here
	plain bool // in the text after a command and a comma, as v1 has
	name  bool // a class's name is next
	open  uint64
}

// tokenizeAHK splits a line of AutoHotkey, version 1 or 2.
func tokenizeAHK(line string, state uint64, toks []editor.Token) ([]editor.Token, uint64) {
	a := ahkScan{lineScan: lineScan{line: line, toks: toks}, start: true}
	text := strings.Trim(line, " \t\r")
	first := a.skip(0, isSpace)
	quote := byte(state >> 8)
	switch kind := state & 0xff; {
	case kind == ahkComment:
		if !strings.HasPrefix(text, "*/") {
			a.to(len(line), editor.TokenComment)
			if strings.HasSuffix(text, "*/") {
				state = 0
			}
			return a.toks, state
		}
		a.to(first+2, editor.TokenComment)
	case kind == ahkSection:
		if !strings.HasPrefix(text, ")") {
			a.to(len(line), editor.TokenString)
			return a.toks, state
		}
		a.to(first, editor.TokenText)
		a.to(first+1, editor.TokenPunctuation)
		a.start = false
		if quote != 0 {
			a.quoted(quote)
		}
	case strings.HasPrefix(text, "(") && !strings.Contains(text, ")"):
		if kind != ahkQuote {
			quote = 0
		}
		a.to(first, editor.TokenText)
		a.to(first+1, editor.TokenPunctuation)
		a.to(len(line), editor.TokenMeta) // its options, as Join
		return a.toks, ahkSection | uint64(quote)<<8
	case strings.HasPrefix(text, "/*"):
		a.to(len(line), editor.TokenComment)
		if len(text) >= 4 && strings.HasSuffix(text, "*/") {
			return a.toks, 0
		}
		return a.toks, ahkComment
	default:
		a.to(first, editor.TokenText)
		a.lineStart()
	}
	for a.i < len(line) {
		a.token()
	}
	return a.toks, a.open
}

// lineStart lexes a hotkey, hotstring or directive that starts the line.
func (a *ahkScan) lineStart() {
	rest := a.line[a.i:]
	if strings.Contains(rest, "::") {
		if m := ahkHotstring.FindStringSubmatch(rest); m != nil {
			a.to(a.i+len(m[0]), editor.TokenMeta)
			if after := strings.TrimSpace(a.line[a.i:]); after != "{" && !strings.ContainsAny(m[1], "xX") {
				a.to(a.comment(a.i), editor.TokenString)
			}
			return
		}
		if m := ahkHotkey.FindString(rest); m != "" {
			a.to(a.i+len(m), editor.TokenMeta)
			return
		}
	}
	if a.at(a.i) == '#' && isLetter(a.at(a.i+1)) {
		end := a.skip(a.i+1, isWord)
		word := strings.ToLower(a.line[a.i:end])
		a.to(end, editor.TokenMeta)
		a.start, a.plain = false, word != "#hotif" && word != "#if"
	}
}

// comment returns where the comment from i on starts, or the line's end.
func (a *ahkScan) comment(i int) int {
	for ; i < len(a.line); i++ {
		if a.line[i] == ';' && (i == 0 || isSpace(a.line[i-1])) {
			return i
		}
	}
	return i
}

// quoted lexes a string from inside it to its closing quote.
func (a *ahkScan) quoted(quote byte) {
	for j := a.i; j < len(a.line); j++ {
		switch a.line[j] {
		case quote:
			a.to(j+1, editor.TokenString)
			return
		case '`':
			a.to(j, editor.TokenString)
			a.to(a.char(j+1), editor.TokenEscape)
			j = a.i - 1
		}
	}
	a.to(len(a.line), editor.TokenString)
	a.open = ahkQuote | uint64(quote)<<8
}

func (a *ahkScan) token() {
	i, c, prev := a.i, a.line[a.i], a.at(a.i-1)
	switch {
	case isSpace(c):
		a.to(a.skip(i, isSpace), editor.TokenText)
		return
	case c == ';' && (i == 0 || isSpace(prev)):
		a.to(len(a.line), editor.TokenComment)
		return
	case c == '`':
		a.to(a.char(i+1), editor.TokenEscape)
	case c == '"' || c == '\'' && !a.plain && !isWord(prev):
		a.to(i+1, editor.TokenString)
		a.quoted(c)
	case c == '%':
		if m := ahkDeref.FindString(a.line[i:]); m != "" {
			a.to(i+len(m), editor.TokenProperty)
			break
		}
		a.plain = a.plain && !isSpace(a.at(i+1)) // % expression
		a.to(i+1, editor.TokenOperator)
	case a.plain:
		a.to(a.skip(i+1, func(c byte) bool { return !isSpace(c) && strings.IndexByte("`\"%", c) < 0 }), editor.TokenText)
	case isWord(c):
		a.word()
		return
	case c == '{' || c == '}':
		a.to(i+1, editor.TokenPunctuation)
		a.start = true
		return
	case strings.IndexByte("()[],.", c) >= 0:
		a.to(i+1, editor.TokenPunctuation)
	case strings.IndexByte("+-*/=<>!~&|^?:", c) >= 0:
		a.to(i+1, editor.TokenOperator)
	default:
		a.to(a.char(i), editor.TokenText)
	}
	a.start = false
}

// word lexes a number, a keyword, a function or another word.
func (a *ahkScan) word() {
	i := a.i
	start, name := a.start, a.name
	a.start, a.name = false, false
	if end := a.number(i); end > i {
		a.to(end, editor.TokenNumber)
		return
	}
	end := a.skip(i, isWord)
	word := strings.ToLower(a.line[i:end])
	after := a.skip(end, isSpace)
	next, assigned := a.at(after), strings.HasPrefix(a.line[after:], ":=")
	member := a.at(i-1) == '.' && i > 1 && !isSpace(a.at(i-2))
	switch {
	case name:
		a.to(end, editor.TokenType)
	case member && a.at(end) == '(':
		a.to(end, editor.TokenFunction)
	case member:
		a.to(end, editor.TokenVariable)
	case !assigned && (ahkKeywords[word] || start && ahkStarts[word]):
		a.to(end, editor.TokenKeyword)
		a.start = word == "else" || word == "try" || word == "finally"
		a.name = word == "class" || word == "extends" || word == "new"
		a.plain = start && next == ','
	case ahkValues[word], strings.HasPrefix(word, "a_"):
		a.to(end, editor.TokenConstant)
	case a.at(end) == '(':
		a.to(end, editor.TokenFunction)
	case start && a.at(end) == ':' && a.comment(end+1) == a.skip(end+1, isSpace): // a label
		a.to(end+1, editor.TokenFunction)
	case start && next == ',': // a command of version 1
		a.to(end, editor.TokenFunction)
		a.plain = true
	case start && (next == 0 || next == ';' || after > end && strings.IndexByte(":=+-*/.|&^<>?", next) < 0):
		a.to(end, editor.TokenFunction)
	case a.at(end) == ':' && !assigned:
		a.to(end, editor.TokenProperty)
	default:
		a.to(end, editor.TokenVariable)
	}
}
