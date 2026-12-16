package textfile

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf16"
)

var utf7Base64 = func() [256]bool {
	var t [256]bool
	for _, c := range []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/") {
		t[c] = true
	}
	return t
}()

// RFC 2152 uses unpadded Base64 of UTF-16BE between '+' and '-'.
// It differs from the modified UTF-7 used by IMAP.
func encodeUTF7(s string) []byte {
	out := make([]byte, 0, len(s))
	var shifted []byte
	flush := func() {
		if len(shifted) == 0 {
			return
		}
		out = append(out, '+')
		out = base64.RawStdEncoding.AppendEncode(out, shifted)
		out = append(out, '-')
		shifted = shifted[:0]
	}
	for _, r := range s {
		if r == '\t' || r == '\r' || r == '\n' || r >= ' ' && r <= '}' && r != '\\' {
			flush()
			out = append(out, byte(r))
			if r == '+' {
				out = append(out, '-')
			}
		} else if r <= 0xffff {
			shifted = binary.BigEndian.AppendUint16(shifted, uint16(r))
		} else {
			a, b := utf16.EncodeRune(r)
			shifted = binary.BigEndian.AppendUint16(shifted, uint16(a))
			shifted = binary.BigEndian.AppendUint16(shifted, uint16(b))
		}
	}
	flush()
	return out
}

func decodeUTF7(s string) (string, error) {
	invalid := errors.New("invalid UTF-7 sequence")
	var out strings.Builder
	out.Grow(len(s))
	codec := base64.RawStdEncoding.Strict()
	var buf []byte
	for len(s) > 0 {
		c := s[0]
		s = s[1:]
		if c != '+' {
			if (c < ' ' && c != '\t' && c != '\r' && c != '\n') || c > '}' || c == '\\' {
				return "", invalid
			}
			out.WriteByte(c)
			continue
		}
		if strings.HasPrefix(s, "-") {
			out.WriteByte('+')
			s = s[1:]
			continue
		}
		n := 0
		for n < len(s) && utf7Base64[s[n]] {
			n++
		}
		need := codec.DecodedLen(n)
		if cap(buf) < need {
			buf = make([]byte, need)
		}
		m, err := codec.Decode(buf[:need], []byte(s[:n]))
		if err != nil || m == 0 || m%2 != 0 {
			return "", invalid
		}
		b := buf[:m]
		for len(b) > 0 {
			r := rune(binary.BigEndian.Uint16(b))
			b = b[2:]
			if utf16.IsSurrogate(r) {
				if len(b) < 2 {
					return "", invalid
				}
				r = utf16.DecodeRune(r, rune(binary.BigEndian.Uint16(b)))
				if r == '\uFFFD' {
					return "", invalid
				}
				b = b[2:]
			}
			out.WriteRune(r)
		}
		s = strings.TrimPrefix(s[n:], "-")
	}
	return out.String(), nil
}
