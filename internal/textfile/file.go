// Package textfile reads and writes the files NotepadGo edits: it detects
// and converts their encoding (encoding.go) and line endings (eol.go), and
// notices when another program changes a file (Stamp).
package textfile

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// File is a document's content: its text and the encoding and line endings
// it is saved in. Text always breaks lines with "\n"; the line ending is
// put in when the File is written and found when it is read.
type File struct {
	Text     string
	Encoding string // an id of Encodings
	EOL      string // an id of LineEndings
}

// Decode decodes the bytes of a file, detecting its encoding and line
// ending.
func Decode(b []byte) (File, error) {
	return DecodeAs(b, DetectEncoding(b))
}

// DecodeAs decodes the bytes of a file with the encoding id, detecting
// its line ending.
func DecodeAs(b []byte, id string) (File, error) {
	text, err := DecodeText(b, id)
	eol, _ := DetectLineEnding(text)
	return File{Text: NormalizeLineEndings(text), Encoding: id, EOL: eol}, err
}

// Encode encodes f as the bytes of a file.
func Encode(f File) ([]byte, error) {
	return EncodeText(ApplyLineEnding(f.Text, f.EOL), f.Encoding)
}

// Stamp is what a file was when it was last read or written: its
// modification time and size, which change when another program writes it.
type Stamp struct {
	Mod  int64 `json:"mod"`
	Size int64 `json:"size"`
}

func StampOf(info fs.FileInfo) Stamp { return Stamp{info.ModTime().UnixNano(), info.Size()} }

// Load reads the file at path, decoded with the encoding id, or with
// the one it detects when id is "".
func Load(path, id string) (File, Stamp, error) {
	h, err := os.Open(path)
	if err != nil {
		return File{}, Stamp{}, err
	}
	defer h.Close()
	info, err := h.Stat()
	if err != nil {
		return File{}, Stamp{}, err
	}
	if !info.Mode().IsRegular() {
		return File{}, Stamp{}, fmt.Errorf("%s is not a file", filepath.Base(path))
	}
	b, err := io.ReadAll(h)
	if err != nil {
		return File{}, Stamp{}, err
	}
	if id == "" {
		id = DetectEncoding(b)
	}
	f, err := DecodeAs(b, id)
	return f, StampOf(info), err
}

// Store writes f to the file at path. It writes in place, as Notepad
// and Notepad++ do, which keeps the file's permissions, owner, links and
// other metadata; the session keeps the text until the save succeeds.
func Store(path string, f File) (Stamp, error) {
	b, err := Encode(f)
	if err != nil {
		return Stamp{}, err
	}
	h, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return Stamp{}, err
	}
	_, err = h.Write(b)
	if err == nil {
		err = h.Sync()
	}
	if cerr := h.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Stamp{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Stamp{}, err
	}
	return StampOf(info), nil
}

// ChangedOnDisk reports whether the file at path is no longer what st
// says it was. A file that is gone is not: saving writes it again.
func ChangedOnDisk(path string, st Stamp) bool {
	info, err := os.Stat(path)
	return err == nil && st != (Stamp{}) && StampOf(info) != st
}
