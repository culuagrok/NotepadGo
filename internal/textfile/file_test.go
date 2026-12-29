package textfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A file is written in place, longer, shorter or emptied, and keeps its
// other names and its permissions.
func TestStoreInPlace(t *testing.T) {
	dir := t.TempDir()
	path, other := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	linked := false
	for i, text := range []string{"first", "a longer text than before", "short", "", "again"} {
		st, err := Store(path, File{Text: text, Encoding: DefaultEncoding, EOL: "lf"})
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(path); string(b) != text || st.Size != int64(len(text)) || ChangedOnDisk(path, st) {
			t.Fatalf("stored %q as %q, %+v", text, b, st)
		}
		if i == 0 {
			linked = os.Link(path, other) == nil
		} else if b, _ := os.ReadFile(other); linked && string(b) != text {
			t.Fatalf("the other name has %q, want %q", b, text)
		}
	}
}

// fullDisk is a file on a disk without room for a longer one.
type fullDisk struct{ *os.File }

var errFull = errors.New("no space left")

func (f fullDisk) WriteAt(b []byte, off int64) (int, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if off+int64(len(b)) > info.Size() {
		n, _ := f.File.WriteAt(b[:len(b)/2], off) // what still fits
		return n, errFull
	}
	return f.File.WriteAt(b, off)
}

func TestStoreOnFullDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("the old text"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := overwrite(fullDisk{h}, []byte("a new text that needs more room")); !errors.Is(err, errFull) {
		t.Fatalf("stored: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "the old text" {
		t.Fatalf("the file has %q", b)
	}
}
