package app

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

var (
	batchCompare = wordSet("equ neq lss leq gtr geq")
	batchTests   = wordSet("exist defined errorlevel cmdextversion")
	batchControl = wordSet("call do else exit for goto if set setlocal endlocal shift")
	// batchVariable matches %name%, %name:a=b%, %1, %~dp0, %%i, %%~nxi and
	// !name!.
	batchVariable = regexp.MustCompile(`^(%%~[A-Za-z]+|%%[^\s%~]|%~[A-Za-z]*[0-9]|%[0-9*]|%[^%\s=][^%]*%|![A-Za-z_][^!\s]*!)`)
)

// Where a line is in the condition of an if.
type batchIf uint8

const (
	batchNoIf  batchIf = iota
	batchTest          // after if
	batchLeft          // in what is compared
	batchRight         // in the last operand, after which a command starts
)

// The states of a line that a ^ goes on from: in the arguments of a
// command, or in the text of an echo.
const (
	batchInArgs = 1
	batchInText = 2
)

type batchScan struct {
	lineScan
	cmd    bool // a command may start here
	text   bool // in text that is shown or set as it is, as echo's
	cond   batchIf
	seen   bool // the operand of the condition has started
	inFor  bool // between for and do
	label  bool // a goto wants its label
	called bool // a call may name a label
}

func tokenizeBatch(line string, state uint64, toks []editor.Token) ([]editor.Token, uint64) {
	b := batchScan{lineScan: lineScan{line: line, toks: toks}, cmd: state == 0, text: state == batchInText}
	goesOn := false
	for b.i < len(line) {
		goesOn = line[b.i] == '^' && b.i == len(line)-1
		b.token()
	}
	switch {
	case !goesOn || b.cmd:
		return b.toks, 0
	case b.text:
		return b.toks, batchInText
	}
	return b.toks, batchInArgs
}

// command makes a command start next.
func (b *batchScan) command() {
	b.cmd, b.text, b.cond, b.seen, b.inFor, b.label, b.called = true, false, batchNoIf, false, false, false, false
}

// operand notes that something of an operand was read.
func (b *batchScan) operand() {
	b.cmd, b.seen = false, true
	if b.cond == batchTest {
		b.cond = batchLeft
	}
}

func (b *batchScan) token() {
	i, c := b.i, b.line[b.i]
	switch {
	case isSpace(c):
		b.to(b.skip(i, isSpace), editor.TokenText)
		if b.cond == batchRight && b.seen {
			b.command()
		}
	case b.cmd && c == '@':
		b.to(i+1, editor.TokenOperator)
	case b.cmd && b.has("::"):
		b.to(len(b.line), editor.TokenComment)
	case b.cmd && c == ':':
		b.to(b.skip(i, func(c byte) bool { return !isSpace(c) && strings.IndexByte("&|<>()", c) < 0 }), editor.TokenFunction)
		b.text, b.cmd = !b.called, false
	case c == '^':
		b.to(b.char(i+1), editor.TokenEscape)
	case c == '"':
		b.to(i+1, editor.TokenString)
		b.quoted()
		b.operand()
	case c == '%' || c == '!':
		b.variable(editor.TokenText)
		b.operand()
	case c == '&' && (b.at(i-1) == '>' || b.at(i-1) == '<') && isDigit(b.at(i+1)): // 2>&1
		b.to(i+2, editor.TokenOperator)
	case c == '&' || c == '|':
		b.to(i+1, editor.TokenOperator)
		b.command()
	case c == '<' || c == '>':
		b.to(i+1, editor.TokenOperator)
	case c == '(':
		if b.cond == batchRight && b.seen {
			b.command()
		}
		if b.text {
			b.to(i+1, editor.TokenText)
		} else {
			b.to(i+1, editor.TokenPunctuation)
		}
	case c == ')':
		// One in the text of an echo ends a block only as the last.
		rest := strings.ToLower(strings.TrimLeft(b.line[i+1:], " \t\r"))
		if rest == "" || strings.IndexByte("&|<>)", rest[0]) >= 0 || strings.HasPrefix(rest, "else") {
			b.to(i+1, editor.TokenPunctuation)
			b.command()
		} else if b.text {
			b.to(i+1, editor.TokenText)
		} else {
			b.to(i+1, editor.TokenPunctuation)
		}
	case b.text:
		b.to(b.chunk(i), editor.TokenText)
	case c == '=':
		if b.cond != batchNoIf && b.at(i+1) == '=' {
			b.to(i+2, editor.TokenOperator)
			b.cond, b.seen = batchRight, false
			return
		}
		b.to(i+1, editor.TokenOperator)
	case c == ',' || c == ';':
		b.to(i+1, editor.TokenPunctuation)
	default:
		b.word()
	}
}

// chunk returns where the run of characters that mean nothing special to
// cmd ends: at least one after i.
func (b *batchScan) chunk(i int) int {
	return b.skip(i+1, func(c byte) bool { return !isSpace(c) && strings.IndexByte(",;=()&|<>\"%!^", c) < 0 })
}

// variable lexes the variable at i, or its first character as kind.
func (b *batchScan) variable(kind editor.TokenKind) {
	if m := batchVariable.FindString(b.line[b.i:]); m != "" {
		b.to(b.char(b.i+len(m)-1), editor.TokenProperty)
	} else if b.has("%%") {
		b.to(b.i+2, editor.TokenEscape)
	} else {
		b.to(b.i+1, kind)
	}
}

// quoted lexes the rest of a quoted string.
func (b *batchScan) quoted() {
	for b.i < len(b.line) {
		switch b.line[b.i] {
		case '"':
			b.to(b.i+1, editor.TokenString)
			return
		case '%', '!':
			b.variable(editor.TokenString)
		default:
			b.to(b.skip(b.i, func(c byte) bool { return c != '"' && c != '%' && c != '!' }), editor.TokenString)
		}
	}
}

// word lexes a command, or a word of its arguments.
func (b *batchScan) word() {
	i := b.i
	end := b.chunk(i)
	word := strings.ToLower(b.line[i:end])
	if b.cmd {
		b.cmd = false
		// cmd takes echo.text, cd.. and cd\dir as a command and the rest.
		if base := b.skip(i, isWord); base > i && base < end {
			switch w := strings.ToLower(b.line[i:base]); w {
			case "echo", "cd", "chdir", "md", "mkdir", "rem", "dir", "goto", "call", "exit", "if", "set":
				end, word = base, w
			}
		}
		b.start(word, end)
		return
	}
	switch {
	case b.label:
		b.label = false
		b.to(end, editor.TokenFunction)
	case b.cond == batchTest && word == "not":
		b.to(end, editor.TokenKeyword)
	case b.cond == batchTest && batchTests[word]:
		b.cond, b.seen = batchRight, false
		b.to(end, editor.TokenKeyword)
	case b.cond == batchTest && word == "/i":
		b.to(end, editor.TokenAttribute)
	case b.cond == batchLeft && b.seen && batchCompare[word]:
		b.cond, b.seen = batchRight, false
		b.to(end, editor.TokenKeyword)
	case b.inFor && word == "in":
		b.to(end, editor.TokenKeyword)
	case b.inFor && word == "do":
		b.to(end, editor.TokenKeyword)
		b.command()
	case (word[0] == '/' || word[0] == '-') && len(word) > 1 && isSpace(b.at(i-1)) && !isDigit(word[1]):
		b.to(end, editor.TokenAttribute)
	case b.number(i) == end:
		b.operand()
		b.to(end, editor.TokenNumber)
	case word == "nul":
		b.operand()
		b.to(end, editor.TokenConstant)
	default:
		b.operand()
		b.to(end, editor.TokenText)
	}
}

// start lexes the command word, which ends at end.
func (b *batchScan) start(word string, end int) {
	if word == "rem" {
		b.to(len(b.line), editor.TokenComment)
		return
	}
	if !batchControl[word] {
		b.to(end, editor.TokenFunction)
		switch word {
		case "echo":
			b.text = true
			if rest := strings.ToLower(strings.TrimSpace(b.line[end:])); rest == "on" || rest == "off" {
				b.to(b.skip(end, isSpace), editor.TokenText)
				b.to(b.i+len(rest), editor.TokenConstant)
			}
		case "title", "prompt":
			b.text = true
		}
		return
	}
	b.to(end, editor.TokenKeyword)
	switch word {
	case "if":
		b.cond, b.seen = batchTest, false
	case "else", "do":
		b.cmd = true
	case "for":
		b.inFor = true
	case "goto":
		b.label = true
	case "call":
		b.cmd, b.called = true, true
	case "set":
		b.assignment()
	}
}

// assignment lexes what follows set, up to the value: name=value,
// "name=value", /a name=1+2 or /p name=question.
func (b *batchScan) assignment() {
	b.to(b.skip(b.i, isSpace), editor.TokenText)
	math := false
	for b.at(b.i) == '/' {
		end := b.chunk(b.i)
		math = math || strings.EqualFold(b.line[b.i:end], "/a")
		b.to(end, editor.TokenAttribute)
		b.to(b.skip(b.i, isSpace), editor.TokenText)
	}
	quoted := b.at(b.i) == '"'
	if quoted {
		b.to(b.i+1, editor.TokenString)
	}
	if j := b.skip(b.i, func(c byte) bool { return strings.IndexByte("=&|<>\"()", c) < 0 }); b.at(j) == '=' {
		if math { // name+=1
			j = b.skip(b.i, isWord)
		}
		b.to(j, editor.TokenProperty)
		if b.at(j) == '=' {
			b.to(j+1, editor.TokenOperator)
		}
	}
	if quoted {
		b.quoted()
	}
	b.text = !math
}
