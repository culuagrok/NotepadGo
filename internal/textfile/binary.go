package textfile

import (
	"encoding/base64"
	"errors"
	"strings"
)

func DecodeBase64(text string) ([]byte, error) {
	text = strings.Join(strings.Fields(text), "")
	if text == "" {
		return nil, errors.New("empty Base64 input")
	}
	codec := base64.StdEncoding
	if !strings.Contains(text, "=") {
		codec = base64.RawStdEncoding
	}
	return codec.Strict().DecodeString(text)
}

// DecodeUU accepts a traditional begin/end block or just its data lines.
// Never take a destination or file mode from untrusted encoded text.
func DecodeUU(text string) ([]byte, error) {
	invalid := errors.New("invalid or truncated uuencoded data")
	lines := strings.Split(NormalizeLineEndings(text), "\n")
	wrapped := false
	for i, line := range lines {
		if strings.HasPrefix(line, "begin ") {
			lines = lines[i+1:]
			wrapped = true
			break
		}
	}
	var out []byte
	ended := false
	for _, line := range lines {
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
			for i := 0; i < 4; i++ {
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
