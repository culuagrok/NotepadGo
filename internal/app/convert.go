package app

import (
	"errors"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"notepad/internal/textfile"
)

type conversion struct {
	name, source, target string
	key                  ui.KeyShortcut
	decode               func(string) ([]byte, error)
}

var conversions = []conversion{
	{"Automatic → SJIS Code (A)", "auto", "shift_jis", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF12}, nil},
	{"E-Mail (JIS → SJIS) Code (M)", "iso-2022-jp", "shift_jis", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF11}, nil},
	{"EUC → SJIS Code (W)", "euc-jp", "shift_jis", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF10}, nil},
	{"UTF-16 → SJIS Code (U)", "utf-16le", "shift_jis", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF9}, nil},
	{"UTF-16 BE → SJIS Code (N)", "utf-16be", "shift_jis", ui.KeyShortcut{}, nil},
	{"UTF-8 → SJIS Code (T)", "utf-8", "shift_jis", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF8}, nil},
	{"UTF-7 → SJIS Code (F)", "utf-7", "shift_jis", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF7}, nil},
	{"SJIS → JIS Code (J)", "shift_jis", "iso-2022-jp", ui.KeyShortcut{Mods: ui.Alt | ui.Shift, Key: ui.KeyF11}, nil},
	{"SJIS → EUC Code (E)", "shift_jis", "euc-jp", ui.KeyShortcut{Mods: ui.Alt | ui.Shift, Key: ui.KeyF10}, nil},
	{"SJIS → UTF-8 Code (8)", "shift_jis", "utf-8", ui.KeyShortcut{Mods: ui.Alt | ui.Shift, Key: ui.KeyF8}, nil},
	{"SJIS → UTF-7 Code (7)", "shift_jis", "utf-7", ui.KeyShortcut{Mods: ui.Alt | ui.Shift, Key: ui.KeyF7}, nil},
	{"Base64 Decode and Save (B)", "", "", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF6}, textfile.DecodeBase64},
	{"uudecode and Save (D)", "", "", ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF5}, textfile.DecodeUU},
}

func (w *workspace) convert(c conversion) {
	n := w.active()
	if n == nil {
		return
	}
	n.syncText()
	if c.decode != nil {
		input := n.code.SelectedText()
		if input == "" {
			input = n.text()
		}
		go saveDecoded(w.win, c, input)
		return
	}
	fail := func(err error) { w.showError(c.name, err) }
	// An unknown Japanese file may have opened as Windows-1252. Some
	// bytes have no Windows-1252 character, so recover them from the
	// original only if it still matches the untouched buffer.
	if n.encoding == "windows-1252" && !n.edited && n.path != "" && n.code.SelectedText() == "" {
		path, version, stamp, post := n.path, n.code.Buffer.Version(), n.stamp, ui.Current().Post
		go func() {
			raw, err := os.ReadFile(path)
			var text string
			if err == nil {
				if textfile.ChangedOnDisk(path, stamp) {
					err = errors.New("the file changed on disk")
				} else {
					text, err = textfile.DecodeSource(raw, c.source)
				}
			}
			post(func() {
				if w.closed || w.active() != n || n.path != path || n.stamp != stamp || n.edited || n.code.Buffer.Version() != version || n.code.SelectedText() != "" {
					return
				}
				if err == nil {
					err = n.convertText(c, func(string) (string, error) { return text, nil })
				}
				if err != nil {
					fail(err)
				}
			})
		}()
		return
	}
	if err := n.convertText(c, func(s string) (string, error) {
		return sourceText(s, n.encoding, c.source)
	}); err != nil {
		fail(err)
	}
}

// Normally the editor already holds Unicode. Reinterpret bytes only for
// a fallback decoding, raw mail, UTF-7, or BOM-less UTF-16 with NULs.
func sourceText(s, current, source string) (string, error) {
	if current == source || current == "utf-8-bom" && source == "utf-8" {
		return s, nil
	}
	if current == "windows-1252" || current == "iso-8859-1" {
		raw, err := textfile.EncodeText(s, current)
		if err != nil {
			return "", err
		}
		return textfile.DecodeSource(raw, source)
	}
	if source == "auto" {
		if current != "utf-8" {
			return s, nil
		}
		source = textfile.JapaneseSource([]byte(s))
	}
	if source == "iso-2022-jp" && (strings.Contains(s, "\x1b") || strings.Contains(s, "=?")) {
		return textfile.DecodeSource([]byte(s), "iso-2022-jp")
	}
	if source == "utf-7" && strings.Contains(s, "+") || (source == "utf-16le" || source == "utf-16be") && strings.ContainsRune(s, 0) {
		return textfile.DecodeSource([]byte(s), source)
	}
	return s, nil
}

func (n *note) convertText(c conversion, decode func(string) (string, error)) error {
	err := n.rewrite(decode, func(text string) error {
		_, err := textfile.EncodeText(text, c.target)
		return err
	})
	if err != nil {
		return err
	}
	n.setEncoding(c.target)
	return nil
}

func saveDecoded(win *mygo.Window, c conversion, input string) {
	data, err := c.decode(input)
	if err == nil {
		var path string
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, DefaultPath: "decoded.bin", Filters: []mygo.FileFilter{allFilter}})
		if err == nil && path != "" {
			err = os.WriteFile(path, data, 0666)
		}
	}
	if err != nil && win != nil {
		mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageError, Message: c.name, Detail: err.Error()})
	}
}
