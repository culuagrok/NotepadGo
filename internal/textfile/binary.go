package textfile

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

func DecodeBase64(text string) ([]byte, error) {
	clean := make([]byte, 0, len(text))
	hasPad := false
	for i := 0; i < len(text); {
		c := text[i]
		if c < utf8.RuneSelf {
			switch c {
			case ' ', '\t', '\n', '\r', '\v', '\f':
			default:
				if c == '=' {
					hasPad = true
				}
				clean = append(clean, c)
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		if !unicode.IsSpace(r) {
			clean = append(clean, text[i:i+size]...)
		}
		i += size
	}
	if len(clean) == 0 {
		return nil, errors.New("empty Base64 input")
	}
	codec := base64.RawStdEncoding
	if hasPad {
		codec = base64.StdEncoding
	}
	codec = codec.Strict()
	out := make([]byte, codec.DecodedLen(len(clean)))
	n, err := codec.Decode(out, clean)
	if err != nil {
		return nil, err
	}
	return out[:n], nil
}

// nextLine returns the next line from s (breaking on CRLF, LF or CR) and the
// remaining text.
func nextLine(s string) (line, rest string, ok bool) {
	if len(s) == 0 {
		return "", "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i], s[i+1:], true
		}
		if s[i] == '\r' {
			if i+1 < len(s) && s[i+1] == '\n' {
				return s[:i], s[i+2:], true
			}
			return s[:i], s[i+1:], true
		}
	}
	return s, "", true
}

// DecodeUU accepts a traditional begin/end block or just its data lines.
// Never take a destination or file mode from untrusted encoded text.
func DecodeUU(text string) ([]byte, error) {
	invalid := errors.New("invalid or truncated uuencoded data")
	wrapped := false
	scan := text
	for {
		line, rest, ok := nextLine(scan)
		if !ok {
			scan = text
			break
		}
		if strings.HasPrefix(line, "begin ") {
			scan = rest
			wrapped = true
			break
		}
		scan = rest
	}
	out := make([]byte, 0, len(scan)*3/4)
	ended := false
	for {
		line, rest, ok := nextLine(scan)
		if !ok {
			break
		}
		scan = rest
		if line == "" {
			continue
		}
		if line == "end" {
			if !ended {
				return nil, invalid
			}
			return out, nil
		}
		if ended || line[0] < ' ' || line[0] > 96 {
			return nil, invalid
		}
		n := int(line[0]-32) & 63
		line = line[1:]
		if n > 45 || len(line) != (n+2)/3*4 {
			return nil, invalid
		}
		if n == 0 {
			ended = true
			continue
		}
		for len(line) > 0 {
			var v uint32
			for i := range 4 {
				if line[i] < 32 || line[i] > 96 {
					return nil, invalid
				}
				v = v<<6 | uint32(line[i]-32)&63
			}
			chunk := [3]byte{byte(v >> 16), byte(v >> 8), byte(v)}
			out = append(out, chunk[:min(3, n)]...)
			n -= 3
			line = line[4:]
		}
	}
	if wrapped || len(out) == 0 {
		return nil, invalid
	}
	return out, nil
}
