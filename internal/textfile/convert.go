package textfile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
)

// JapaneseSource detects common Japanese encodings for Automatic → SJIS.
// Keep ordinary file opening's Western fallback independent of this command.
func JapaneseSource(b []byte) string {
	id := DetectEncoding(b)
	if id == "utf-16le" || id == "utf-16be" || id == "utf-8-bom" {
		return id
	}
	if bytes.Contains(b, []byte("\x1b$")) || bytes.Contains(b, []byte("=?")) && bytes.Contains(bytes.ToLower(b), []byte("=?iso-2022-jp?")) {
		return "iso-2022-jp"
	}
	if len(b) >= 4 && len(b)%2 == 0 && bytes.IndexByte(b, 0) >= 0 {
		// BOM-less UTF-16 with ASCII: NULs in alternating bytes.
		var even, odd int
		for i, c := range b {
			if c == 0 {
				if i%2 == 0 {
					even++
				} else {
					odd++
				}
			}
		}
		if odd > even && odd*8 >= len(b) {
			return "utf-16le"
		}
		if even > odd && even*8 >= len(b) {
			return "utf-16be"
		}
	}
	if id == "utf-8" && bytes.IndexByte(b, '+') >= 0 {
		if s, err := decodeUTF7(string(b)); err == nil && strings.ContainsFunc(s, func(r rune) bool {
			return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
		}) {
			return "utf-7"
		}
	}
	if id != "windows-1252" {
		return id
	}
	// EUC-JP double-byte text can also look like Shift_JIS halfwidth kana.
	// Prefer a valid EUC-JP sequence in that ambiguous case.
	if text, err := DecodeText(b, "euc-jp"); err == nil && !strings.ContainsRune(text, utf8.RuneError) {
		return "euc-jp"
	}
	return "shift_jis"
}

// DecodeSource rejects malformed bytes instead of saving replacement
// characters. ISO-2022-JP mail can contain both raw escapes and MIME words.
func DecodeSource(b []byte, source string) (string, error) {
	if source == "auto" {
		source = JapaneseSource(b)
	}
	text, err := DecodeText(b, source)
	if err != nil {
		return "", err
	}
	if source == "iso-2022-jp" {
		dec := mime.WordDecoder{CharsetReader: func(charset string, in io.Reader) (io.Reader, error) {
			if strings.EqualFold(charset, "iso-2022-jp") {
				return japanese.ISO2022JP.NewDecoder().Reader(in), nil
			}
			return nil, fmt.Errorf("unsupported mail charset %q", charset)
		}}
		text, err = dec.DecodeHeader(text)
		if err != nil {
			return "", err
		}
	}
	if strings.ContainsRune(text, utf8.RuneError) {
		return "", errors.New("invalid input for " + EncodingByID(source).Label)
	}
	return NormalizeLineEndings(text), nil
}
