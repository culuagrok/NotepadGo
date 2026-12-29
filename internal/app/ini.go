package app

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

var iniConstants = wordSet("true false yes no on off none null")

// tokenizeINI splits a line of an INI file: a [section], a comment, or
// name=value. Its lines stand alone. A # or a quote in a value is text, as
// in a color or an English sentence.
func tokenizeINI(line string, _ uint64, toks []editor.Token) ([]editor.Token, uint64) {
	s := lineScan{line: line, toks: toks}
	s.to(s.skip(0, isSpace), editor.TokenText)
	switch c := s.at(s.i); c {
	case ';', '#':
		s.to(len(line), editor.TokenComment)
	case '[':
		if end := strings.LastIndexByte(line, ']'); end > s.i {
			s.to(end+1, editor.TokenType)
		}
	default:
		if eq := strings.IndexByte(line, '='); eq >= s.i {
			s.to(s.i+len(strings.TrimRight(line[s.i:eq], " \t")), editor.TokenProperty)
			s.to(eq, editor.TokenText)
			s.to(eq+1, editor.TokenOperator)
			s.to(s.skip(s.i, isSpace), editor.TokenText)
			if q := s.at(s.i); q == '"' || q == '\'' {
				if n := strings.IndexByte(line[s.i+1:], q); n >= 0 {
					s.to(s.i+n+2, editor.TokenString)
				}
			}
		}
	}
	// The value, up to a comment after a space.
	end := len(line)
	for j := s.i; j < len(line); j++ {
		if line[j] == ';' && j > 0 && isSpace(line[j-1]) {
			end = j
			break
		}
	}
	value := strings.TrimRight(line[s.i:end], " \t\r")
	switch {
	case s.i > 0 && s.at(s.i-1) == ']':
	case s.number(s.i) == s.i+len(value):
		s.to(s.i+len(value), editor.TokenNumber)
	case iniConstants[strings.ToLower(value)]:
		s.to(s.i+len(value), editor.TokenConstant)
	}
	s.to(end, editor.TokenText)
	s.to(len(line), editor.TokenComment)
	return s.toks, 0
}
