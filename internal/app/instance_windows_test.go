package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The instance lock is in the same folder whatever TEMP a launch has.
func TestUseOwnTemp(t *testing.T) {
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(local, "Temp")
	if _, err := os.Stat(want); err != nil {
		t.Skip(err)
	}
	other := t.TempDir()
	for _, set := range []bool{true, false} {
		t.Setenv("TEMP", other)
		t.Setenv("TMP", other)
		if !set {
			os.Unsetenv("TMP")
		}
		restore := useOwnTemp()
		if got := filepath.Clean(os.TempDir()); !strings.EqualFold(got, want) {
			t.Errorf("TMP set %v: temporary files in %s, want %s", set, got, want)
		}
		restore()
		if got, ok := os.LookupEnv("TMP"); ok != set || set && got != other {
			t.Errorf("TMP set %v: restored to %q, %v", set, got, ok)
		}
		if got := filepath.Clean(os.TempDir()); !strings.EqualFold(got, other) {
			t.Errorf("TMP set %v: after restore, temporary files in %s, want %s", set, got, other)
		}
	}
}
