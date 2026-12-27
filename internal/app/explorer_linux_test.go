package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The rename for file systems that have no better one never replaces a file,
// and never deletes one that took the place of the renamed one.
func TestRenameByLink(t *testing.T) {
	dir := t.TempDir()
	at := func(n string) string { return filepath.Join(dir, n) }
	putFiles(t, dir, "a", "b", "other")
	info := func(n string) fs.FileInfo {
		t.Helper()
		i, err := os.Lstat(at(n))
		if err != nil {
			t.Fatal(err)
		}
		return i
	}
	entries := func(want ...string) {
		t.Helper()
		list, _ := os.ReadDir(dir)
		var got []string
		for _, e := range list {
			got = append(got, e.Name()+"="+read(t, at(e.Name())))
		}
		if len(got) != len(want) {
			t.Fatalf("the folder has %q, not %q", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("the folder has %q, not %q", got, want)
			}
		}
	}
	if err := renameByLink(at("a"), at("b"), info("a")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("onto another file: %v", err)
	}
	entries("a=text of a", "b=text of b", "other=text of other")
	// The file chosen went, and another has its place.
	if err := renameByLink(at("a"), at("new"), info("other")); !errors.Is(err, errEntryChanged) {
		t.Errorf("a file replaced: %v", err)
	}
	entries("a=text of a", "b=text of b", "other=text of other")
	// It is replaced once it has its new name.
	if err := dropName(at("a"), info("other")); !errors.Is(err, errEntryChanged) {
		t.Errorf("a file replaced late: %v", err)
	}
	entries("a=text of a", "b=text of b", "other=text of other")
	if err := renameByLink(at("a"), at("new"), info("a")); err != nil {
		t.Errorf("a rename: %v", err)
	}
	entries("b=text of b", "new=text of a", "other=text of other")
}
