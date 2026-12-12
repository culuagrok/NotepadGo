package textfile

import (
	"bytes"
	"strings"
	"testing"
)

func TestJapaneseConversion(t *testing.T) {
	const sample = "日本語のテスト"
	for _, id := range []string{"utf-8", "utf-16le", "utf-16be", "utf-7", "iso-2022-jp", "euc-jp", "shift_jis"} {
		t.Run(id, func(t *testing.T) {
			raw, err := EncodeText(sample, id)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeSource(raw, id)
			if err != nil || got != sample {
				t.Fatalf("decode: %q %v", got, err)
			}
			got, err = DecodeSource(raw, "auto")
			if err != nil || got != sample {
				t.Fatalf("auto detected %s: %q %v", JapaneseSource(raw), got, err)
			}
			if _, err := EncodeText(got, "shift_jis"); err != nil {
				t.Fatal(err)
			}
		})
	}
	mail := []byte("From: =?iso-2022-jp?B?GyRCQ10lUSVzJUAbKEI=?=\r\n\r\n\x1b$BF|K\\8l\x1b(B")
	got, err := DecodeSource(mail, "iso-2022-jp")
	if err != nil || got != "From: 竹パンダ\n\n日本語" {
		t.Fatalf("JIS mail: %q, %v", got, err)
	}
	for _, id := range []string{"utf-8", "shift_jis", "euc-jp", "utf-16le", "utf-16be"} {
		if _, err := DecodeSource([]byte{0x81}, id); err == nil {
			t.Errorf("%s accepted invalid sequence", id)
		}
	}
}

func TestUTF7(t *testing.T) {
	for _, tc := range []struct{ plain, encoded string }{
		{"A≢Α.", "A+ImIDkQ-."},
		{"日本語", "+ZeVnLIqe-"},
		{"1 + 1 = 2", "1 +- 1 = 2"},
		{"🙂", "+2D3eQg-"},
	} {
		if s := string(encodeUTF7(tc.plain)); s != tc.encoded {
			t.Errorf("encoded %q as %q", tc.plain, s)
		}
		if s, err := decodeUTF7(tc.encoded); err != nil || s != tc.plain {
			t.Errorf("decoded %q as %q: %v", tc.encoded, s, err)
		}
	}
	for _, bad := range []string{"+", "+A-", "+AAAAB-", "+2AA-", "あ"} {
		if _, err := decodeUTF7(bad); err == nil {
			t.Errorf("accepted malformed UTF-7 %q", bad)
		}
	}
}

func TestBinaryDecoders(t *testing.T) {
	if got, err := DecodeBase64("AABh\r\n/w=="); err != nil || !bytes.Equal(got, []byte{0, 0, 'a', 255}) {
		t.Fatalf("base64: %x %v", got, err)
	}
	if _, err := DecodeBase64("!ABC"); err == nil {
		t.Error("accepted bad base64")
	}
	for _, s := range []string{"#0V%T", "begin 644 ../file.txt\r\n#0V%T\r\n" + string(rune(96)) + "\r\nend\r\n"} {
		if got, err := DecodeUU(s); err != nil || string(got) != "Cat" {
			t.Fatalf("uu: %q %v", got, err)
		}
	}
	for _, s := range []string{"begin 644 file\n#0V%T", "#0V", strings.Repeat("x", 61), "#0V%T\nend"} {
		if _, err := DecodeUU(s); err == nil {
			t.Errorf("accepted bad uu data %q", s)
		}
	}
}
