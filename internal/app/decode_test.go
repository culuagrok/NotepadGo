//go:build testbuild

package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
)

// Exercise the real dialog calls without opening a native window.
func TestMain(m *testing.M) { os.Exit(apptest.Run(m)) }

func TestDecodeAndSave(t *testing.T) {
	for _, tc := range []struct {
		key                ui.Key
		query, input, want string
	}{
		{ui.KeyF5, "uudecode", "#0V%T", "Cat"},
		{ui.KeyF6, "base64", "AABh/w==", "\x00\x00a\xff"},
	} {
		for _, palette := range []bool{false, true} {
			apptest.Reset()
			dir := t.TempDir()
			dst := filepath.Join(dir, "decoded.bin")
			apptest.AnswerSave(dst)
			w := newGroup(nil).newWorkspace()
			n := testNote(t, filepath.Join(dir, "encoded.txt"), "ignore "+tc.input+" tail")
			w.add(n, false)
			tt := ui.NewTester(w.view, 900, 480)
			tt.Frame()
			n.code.Select(7, 7+len(tc.input))
			if palette {
				runPalette(t, tt, tc.query)
			} else {
				tt.Key(ui.Alt, tc.key)
				tt.Frame()
			}
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
				if b, err := os.ReadFile(dst); err == nil && string(b) == tc.want {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			tt.Close()
			if b, err := os.ReadFile(dst); err != nil || string(b) != tc.want || n.content() != n.saved {
				t.Fatalf("%s via palette=%v: %q, %v, dialogs %v", tc.query, palette, b, err, apptest.Dialogs())
			}
		}
	}
}
