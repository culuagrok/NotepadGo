package textfile

import (
	"runtime"
	"strings"
)

// LineEnding is one line ending offered in File > Line Endings.
type LineEnding struct {
	ID    string // stable id, used for menu item IDs
	Label string // menu label
	Short string // status bar label
	Seq   string // the characters that end a line
}

var LineEndings = []LineEnding{
	{"crlf", "Windows (CR+LF)", "CR+LF", "\r\n"},
	{"lf", "Unix (LF)", "LF", "\n"},
	{"cr", "Classic Mac (CR)", "CR", "\r"},
}

// DefaultLineEnding is the ending of a new document: the platform's.
func DefaultLineEnding() string {
	if runtime.GOOS == "windows" {
		return "crlf"
	}
	return "lf"
}

func LineEndingByID(id string) LineEnding {
	for _, e := range LineEndings {
		if e.ID == id {
			return e
		}
	}
	return LineEndingByID(DefaultLineEnding())
}

// DetectLineEnding returns the most common line ending in text (CR+LF, LF
// or CR), like Notepad4's EditDetectEOLMode, and whether the text mixes
// several. Text without a line break gets the default ending.
func DetectLineEnding(text string) (id string, mixed bool) {
	var crlf, lf, cr int
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				crlf++
				i++
			} else {
				cr++
			}
		case '\n':
			lf++
		}
	}
	kinds := 0
	for _, n := range []int{crlf, lf, cr} {
		if n > 0 {
			kinds++
		}
	}
	switch {
	case kinds == 0:
		return DefaultLineEnding(), false
	case crlf >= lf && crlf >= cr:
		id = "crlf"
	case lf >= cr:
		id = "lf"
	default:
		id = "cr"
	}
	return id, kinds > 1
}

// NormalizeLineEndings turns every CR+LF, CR and LF in text into "\n", the
// form the editor keeps text in.
func NormalizeLineEndings(text string) string {
	if !strings.ContainsRune(text, '\r') {
		return text
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

// ApplyLineEnding turns the "\n" line breaks of text into the ending id. Any
// other breaks are normalized first, so the result is never mixed.
func ApplyLineEnding(text, id string) string {
	text = NormalizeLineEndings(text)
	if seq := LineEndingByID(id).Seq; seq != "\n" {
		text = strings.ReplaceAll(text, "\n", seq)
	}
	return text
}
