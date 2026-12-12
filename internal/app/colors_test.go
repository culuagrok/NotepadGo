package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Each color of a note reads well: its text on its paper.
func TestNoteColors(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range noteColors {
		if seen[c.id] {
			t.Errorf("two colors are %q", c.id)
		}
		seen[c.id] = true
		th := windowTheme("paper", c.id, ui.Preferences{})
		if c.theme == nil {
			if pt := paperTheme(); th == nil || th.Background != pt.Background {
				t.Errorf("%q: not the theme's", c.id)
			}
			continue
		}
		if th.Resolve(th.Background) != style.Hex(c.swatch) {
			t.Errorf("%s: the background is not its swatch", c.id)
		}
		if r := contrast(th.Resolve(th.Text), th.Resolve(th.Background)); r < 7 {
			t.Errorf("%s: text contrast %.1f, want 7 or more", c.id, r)
		}
		if r := contrast(th.Resolve(th.TextMuted), th.Resolve(th.Surface)); r < 4.5 {
			t.Errorf("%s: muted text on the bar contrast %.1f, want 4.5 or more", c.id, r)
		}
	}
}

// A note shows its color, and its editor GitHub's colors of code rather
// than those of a theme made for other paper; made a window again, it
// shows the theme.
func TestNoteColorShows(t *testing.T) {
	defer lookID.Set(lookID.Get())
	lookID.Set("coffee")
	g := newGroup(nil)
	w := g.newWorkspace()
	n := testNote(t, filepath.Join(t.TempDir(), "a.txt"), "a\n")
	w.add(n, false)
	w.sticky = true
	var bg style.Color
	tt := ui.NewTester(func() {
		w.view()
		ui.Effect(func() { bg = ui.Current().Theme().Resolve(style.Palette.Background) })
	}, 340, 300)
	tt.Frame()
	if want := coffeeTheme().Background; bg != want {
		t.Errorf("a note of the theme's color: %v, want %v", bg, want)
	}
	w.setColor("yellow")
	tt.Frame()
	if want := style.Hex("#fff7c2"); bg != want {
		t.Errorf("a yellow note: %v, want %v", bg, want)
	}
	if n.code.Theme != nil {
		t.Error("a yellow note colors code as Coffee does")
	}
	w.newStickyNote()
	if nw := g.windows[len(g.windows)-1]; nw.color != "yellow" {
		t.Errorf("a new note from a yellow one is %q", nw.color)
	}
	w.setSticky(false)
	tt.Frame()
	if want := coffeeTheme().Background; bg != want {
		t.Errorf("the window again: %v, want %v", bg, want)
	}
	if n.code.Theme != codeThemes["coffee"] {
		t.Error("the window again does not color code as Coffee does")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("signals written while the view is made: %v", o)
	}
}
