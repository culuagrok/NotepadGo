package app

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// PowerShell's state is a stack of what the line is inside, 8 bits each,
// the innermost lowest: the kind in 3 bits and, for the code of a $(…) in
// a string, the parentheses open in it in 5.
const (
	psCode = iota + 1 // $(…) in a string
	psDouble
	psSingle
	psHereDouble
	psHereSingle
	psComment
)

var (
	psKeywords = wordSet(`begin break catch class clean configuration continue data do dynamicparam else elseif end enum exit
		filter finally for foreach function hidden if param process return static switch default throw trap try until using while workflow`)
	psOperators = func() map[string]bool {
		m := wordSet("and or not xor band bor bnot bxor shl shr is isnot as f join split isplit csplit")
		for w := range wordSet("eq ne gt ge lt le like notlike match notmatch contains notcontains in notin replace") {
			m[w], m["i"+w], m["c"+w] = true, true, true
		}
		return m
	}()
)

type psScan struct {
	lineScan
	stack uint64
	// cmd tells that a command may start here, and name, unless zero, the
	// kind of the name that a keyword such as function wants next.
	cmd  bool
	name editor.TokenKind
}

func tokenizePowerShell(line string, state uint64, toks []editor.Token) ([]editor.Token, uint64) {
	p := psScan{lineScan: lineScan{line: line, toks: toks}, stack: state, cmd: true}
	for p.i < len(line) {
		switch p.stack & 7 {
		case 0, psCode:
			p.code()
		case psComment:
			if end := strings.Index(line[p.i:], "#>"); end >= 0 {
				p.to(p.i+end+2, editor.TokenComment)
				p.pop()
			} else {
				p.to(len(line), editor.TokenComment)
			}
		default:
			p.text()
		}
	}
	return p.toks, p.stack
}

// push enters what kind is, unless too much is open already.
func (p *psScan) push(kind uint64) bool {
	if p.stack>>56 != 0 {
		return false
	}
	p.stack = p.stack<<8 | kind
	return true
}

func (p *psScan) pop() { p.stack >>= 8 }

// text lexes the string that the line is in, up to its end or a $(.
func (p *psScan) text() {
	kind := p.stack & 7
	expands := kind == psDouble || kind == psHereDouble
	here := kind == psHereDouble || kind == psHereSingle
	quote := byte('\'')
	if expands {
		quote = '"'
	}
	p.cmd = false
	if here && p.i == 0 && p.at(0) == quote && p.at(1) == '@' {
		p.to(2, editor.TokenString)
		p.pop()
		return
	}
	for j := p.i; j < len(p.line); {
		c := p.line[j]
		switch {
		case !here && c == quote:
			if p.at(j+1) == quote { // a doubled quote is one in the string
				j += 2
				continue
			}
			p.to(j+1, editor.TokenString)
			p.pop()
			return
		case expands && c == '`':
			p.to(j, editor.TokenString)
			j = p.char(j + 1)
			p.to(j, editor.TokenEscape)
			continue
		case expands && c == '$' && p.at(j+1) == '(':
			p.to(j, editor.TokenString)
			if p.push(psCode) {
				p.to(j+2, editor.TokenEscape)
				p.cmd = true
				return
			}
		case expands && c == '$' && (isWord(p.at(j+1)) || p.at(j+1) == '{'):
			p.to(j, editor.TokenString)
			j = p.variable(j)
			p.to(j, editor.TokenProperty)
			continue
		}
		j++
	}
	p.to(len(p.line), editor.TokenString)
}

// variable returns where the variable whose $ is at i ends, as $name,
// $env:name or ${any name}: right after the $ when it has no name.
func (p *psScan) variable(i int) int {
	i++
	switch c := p.at(i); {
	case c == '{':
		if end := strings.IndexByte(p.line[i:], '}'); end >= 0 {
			return i + end + 1
		}
		return len(p.line)
	case c == '$' || c == '?' || c == '^':
		return i + 1
	}
	i = p.skip(i, isWord)
	if p.at(i) == ':' && isWord(p.at(i+1)) {
		i = p.skip(i+1, isWord)
	}
	return i
}

// code lexes a token of code.
func (p *psScan) code() {
	i, c, prev := p.i, p.line[p.i], p.at(p.i-1)
	operand := isWord(prev) || prev == ')' || prev == ']' || prev == '}'
	switch {
	case isSpace(c):
		p.to(p.skip(i, isSpace), editor.TokenText)
	case p.has("<#"):
		p.push(psComment)
		p.to(i+2, editor.TokenComment)
	case c == '#' && !isWord(prev):
		p.to(len(p.line), editor.TokenComment)
	case c == '@' && (p.at(i+1) == '"' || p.at(i+1) == '\'') && p.next(i+2) == 0:
		kind := uint64(psHereDouble)
		if p.at(i+1) == '\'' {
			kind = psHereSingle
		}
		p.push(kind)
		p.to(len(p.line), editor.TokenString)
	case c == '"' || c == '\'':
		kind := uint64(psDouble)
		if c == '\'' {
			kind = psSingle
		}
		if !p.push(kind) {
			p.to(len(p.line), editor.TokenString)
			return
		}
		p.to(i+1, editor.TokenString)
	case c == '$':
		p.cmd = false
		end := p.variable(i)
		switch strings.ToLower(p.line[i:end]) {
		case "$":
			p.to(end, editor.TokenOperator)
		case "$true", "$false", "$null":
			p.to(end, editor.TokenConstant)
		default:
			p.to(end, editor.TokenProperty)
		}
	case c == '@':
		if isLetter(p.at(i + 1)) { // splatting, @options
			p.cmd = false
			p.to(p.skip(i+1, isWord), editor.TokenProperty)
			return
		}
		p.to(i+1, editor.TokenOperator)
	case c == '`':
		p.to(p.char(i+1), editor.TokenEscape)
	case c == '[' && isLetter(p.at(i+1)) && !isWord(prev) && prev != ')': // not an index
		p.typeName()
	case c == '-':
		p.dash(operand)
	case isWord(c):
		p.word()
	case c == '.' && p.cmd && (p.at(i+1) == '\\' || p.at(i+1) == '/' || p.has("..\\") || p.has("../")):
		p.cmd = false
		p.to(p.path(i), editor.TokenFunction)
	case c == '.' && p.cmd && isSpace(p.at(i+1)): // runs a script here
		p.to(i+1, editor.TokenOperator)
	case c == '(':
		if p.stack&7 == psCode && p.stack>>3&31 < 31 {
			p.stack += 1 << 3
		}
		p.cmd = true
		p.to(i+1, editor.TokenPunctuation)
	case c == ')':
		p.cmd = false
		if p.stack&7 == psCode {
			if p.stack>>3&31 == 0 {
				p.to(i+1, editor.TokenEscape)
				p.pop()
				return
			}
			p.stack -= 1 << 3
		}
		p.to(i+1, editor.TokenPunctuation)
	case c == '{' || c == '}' || c == ';':
		p.cmd, p.name = true, 0
		p.to(i+1, editor.TokenPunctuation)
	case c == '|' || c == '&' || c == '=':
		p.cmd = true
		p.to(i+1, editor.TokenOperator)
	case strings.IndexByte("+*/%!<>?", c) >= 0:
		p.cmd = false
		p.to(i+1, editor.TokenOperator)
	default: // ] , . : and the like
		p.to(i+1, editor.TokenPunctuation)
	}
}

// typeName lexes a type in brackets, as [int] or [List[string]], or the
// name of an attribute, as [Parameter(…)].
func (p *psScan) typeName() {
	end := p.skip(p.i+1, func(c byte) bool { return isWord(c) || c == '.' })
	if p.at(end) == '(' {
		p.to(p.i+1, editor.TokenPunctuation)
		p.to(end, editor.TokenMeta)
		return
	}
	for depth := 0; p.i < len(p.line); {
		switch c := p.line[p.i]; {
		case isWord(c):
			p.to(p.skip(p.i, func(c byte) bool { return isWord(c) || c == '.' || c == '+' }), editor.TokenType)
			continue
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c != ',' && c != ' ':
			return
		}
		p.to(p.i+1, editor.TokenPunctuation)
		if depth == 0 {
			return
		}
	}
}

// dash lexes a - and what it starts: an operator, as -eq, a parameter, as
// -Path or --path, or a minus.
func (p *psScan) dash(operand bool) {
	p.cmd = false
	j := p.i + 1
	if p.at(j) == '-' && !operand {
		j++
	}
	if isLetter(p.at(j)) {
		end := p.skip(j, func(c byte) bool { return isWord(c) || c == '-' })
		if op := p.skip(j, isWord); psOperators[strings.ToLower(p.line[j:op])] && op == end {
			p.to(end, editor.TokenOperator)
			return
		}
		if !operand {
			p.to(end, editor.TokenAttribute)
			return
		}
	}
	p.to(p.i+1, editor.TokenOperator)
}

// path returns where the command at i ends, which may be a path.
func (p *psScan) path(i int) int {
	return p.skip(i, func(c byte) bool { return isWord(c) || strings.IndexByte("-.:\\/+", c) >= 0 })
}

// afterVariable reports whether only spaces are between a variable and i,
// as before the in of a foreach.
func (p *psScan) afterVariable() bool {
	n := len(p.toks)
	return n > 1 && p.toks[n-1].Kind == editor.TokenText && p.toks[n-2].Kind == editor.TokenProperty
}

// word lexes a word: a keyword or a command where one may start, a member
// after a dot, a key before =, or an argument.
func (p *psScan) word() {
	i := p.i
	if end := p.number(i); end > i {
		p.cmd = false
		p.to(end, editor.TokenNumber)
		return
	}
	end := i
	for end < len(p.line) && (isWord(p.line[end]) || p.line[end] == '-' && isWord(p.at(end+1))) {
		end++
	}
	word := strings.ToLower(p.line[i:end])
	cmd := p.cmd
	p.cmd = false
	member := p.at(i-1) == '.' && !isSpace(p.at(i-2)) && p.at(i-2) != 0 || p.at(i-1) == ':' && p.at(i-2) == ':'
	switch {
	case p.name != 0:
		kind := p.name
		p.name = 0
		if kind == editor.TokenKeyword { // using namespace System.IO
			p.name = editor.TokenType
		} else {
			end = p.path(i)
		}
		p.to(end, kind)
	case member && p.at(end) == '(':
		p.to(end, editor.TokenFunction)
	case member:
		p.to(end, editor.TokenVariable)
	case cmd && p.next(end) == '=':
		p.to(end, editor.TokenProperty)
	case cmd && psKeywords[word], word == "in" && p.afterVariable():
		switch word {
		case "function", "filter", "workflow", "configuration":
			p.name = editor.TokenFunction
		case "class", "enum":
			p.name = editor.TokenType
		case "using":
			p.name = editor.TokenKeyword
		}
		p.cmd = true
		p.to(end, editor.TokenKeyword)
	case p.at(end) == '(':
		p.to(end, editor.TokenFunction)
	case cmd:
		p.to(p.path(i), editor.TokenFunction)
	default:
		p.to(end, editor.TokenText)
	}
}
