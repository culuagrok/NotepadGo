package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View > Alternate Line Colors stripes the lines around the view in the
// colors of the settings, under the live preview's fills, and only there.
func TestLineStripes(t *testing.T) {
	g := newGroup(nil)
	w := g.newWorkspace()
	var b strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&b, "line %d\n", i+1)
	}
	n := testNote(t, filepath.Join(t.TempDir(), "a.txt"), b.String())
	w.add(n, false)
	tt := ui.NewTester(w.view, 500, 400)
	defer tt.Close()
	tt.Frame()
	if len(n.code.LineBackgrounds) != 0 {
		t.Fatalf("stripes while off: %d", len(n.code.LineBackgrounds))
	}
	w.toggleLineStripes()
	tt.Frame()
	tt.Frame()
	bgs := n.code.LineBackgrounds
	if len(bgs) == 0 {
		t.Fatal("no stripes once on")
	}
	if len(bgs) > stripeMargin {
		t.Errorf("%d stripes for 5000 lines, want a window", len(bgs))
	}
	for _, bg := range bgs {
		if bg.First%2 == 0 || bg.First != bg.Last {
			t.Fatalf("by default only even lines (as numbered) fill: %+v", bg)
		}
	}
	if dir := os.Getenv("NOTEPAD_STRIPES_PNG"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "stripes.png"))
		if err == nil {
			png.Encode(f, tt.Image())
			f.Close()
		}
	}

	g.oddLineColor = "#ff000020"
	g.redraw()
	tt.Frame()
	odd, even := 0, 0
	for _, bg := range n.code.LineBackgrounds {
		if bg.First%2 == 0 {
			odd++
			if bg.Color != style.Hex("#ff000020") {
				t.Fatalf("odd line color %v", bg.Color)
			}
		} else {
			even++
		}
	}
	if odd == 0 || even == 0 {
		t.Errorf("both colors set: %d odd, %d even stripes", odd, even)
	}

	// Far down, the window follows the view.
	n.code.ScrollTo(4000)
	tt.Frame()
	n.syncStripes(-1)
	lo, hi := n.code.VisibleLines()
	if n.stripes.first > lo || n.stripes.last < hi {
		t.Errorf("window %d–%d, view %d–%d", n.stripes.first, n.stripes.last, lo, hi)
	}

	// The live preview's fills go over the stripes and stay as they move.
	n.liveLines = nil
	n.composeLineBackgrounds()
	before := len(n.code.LineBackgrounds)
	n.liveLines = append(n.liveLines, n.code.LineBackgrounds[0])
	n.composeLineBackgrounds()
	if len(n.code.LineBackgrounds) != before+1 {
		t.Errorf("live fills not kept beside the stripes")
	}

	w.toggleLineStripes()
	tt.Frame()
	if len(n.code.LineBackgrounds) != 1 {
		t.Errorf("off again: %d backgrounds, want the live fill alone", len(n.code.LineBackgrounds))
	}

	// Paper mode shows its ruling, not stripes.
	w.toggleLineStripes()
	n.setPaper(true, false)
	tt.Frame()
	if !n.stripes.colors.none() {
		t.Error("stripes in paper mode")
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("signals written while the view is made: %v", o)
	}
}

func TestLineColorSetting(t *testing.T) {
	g := newGroup(nil)
	for _, d := range g.definitions() {
		if d.key != "editor.oddLineColor" {
			continue
		}
		for _, ok := range []string{"", "auto", "#80808018", "#abc"} {
			if err := d.validate(ok); err != nil {
				t.Errorf("%q: %v", ok, err)
			}
		}
		if d.validate("pink") == nil {
			t.Error("pink is not a hex color")
		}
		return
	}
	t.Fatal("no editor.oddLineColor setting")
}
