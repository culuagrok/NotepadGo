package app

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Each look of View > Theme has a theme of its appearance, its text
// readable on its background, and keeps its accent over the desktop's.
func TestLooks(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range looks {
		for _, l := range g {
			if seen[l.id] {
				t.Errorf("two looks are %q", l.id)
			}
			seen[l.id] = true
			if got, ok := lookByID(l.id); !ok || got.label != l.label {
				t.Errorf("lookByID(%q) = %v, %v", l.id, got.label, ok)
			}
			th := windowTheme(l.id, "", ui.Preferences{Accent: style.Hex("#ff0000")})
			if l.theme == nil {
				if th != nil {
					t.Errorf("%s: a theme of its own", l.id)
				}
				continue
			}
			if th == nil {
				t.Fatalf("%s: no theme", l.id)
			}
			if want := l.source == "dark"; th.Dark != want {
				t.Errorf("%s: dark %v, its appearance %q", l.id, th.Dark, l.source)
			}
			if th.Accent == style.Hex("#ff0000") {
				t.Errorf("%s: takes the desktop's accent", l.id)
			}
			if r := contrast(th.Resolve(th.Text), th.Resolve(th.Background)); r < 7 {
				t.Errorf("%s: text contrast %.1f, want 7 or more", l.id, r)
			}
			if r := contrast(th.Resolve(th.TextMuted), th.Resolve(th.Background)); r < 4.5 {
				t.Errorf("%s: muted text contrast %.1f, want 4.5 or more", l.id, r)
			}
		}
	}
	if _, ok := lookByID("nope"); ok {
		t.Error("lookByID found a look that is not")
	}
}

// contrast is the WCAG contrast ratio of two colors.
func contrast(a, b style.Color) float64 {
	lum := func(c style.Color) float64 {
		ch := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// The window shows the look chosen, and changes with it, leaving no read
// untracked and no signal written while the view is made.
func TestWindowFollowsLook(t *testing.T) {
	defer lookID.Set(lookID.Get())
	w := newGroup(nil).newWorkspace()
	w.add(testNote(t, filepath.Join(t.TempDir(), "a.txt"), "text\n"), false)
	var bg style.Color
	tt := ui.NewTester(func() {
		w.view()
		ui.Effect(func() { bg = ui.Current().Theme().Resolve(style.Palette.Background) })
	}, 900, 400)
	tt.Frame()
	for _, id := range []string{"paper", "gray", "midnight", "coffee", "mint"} {
		lookID.Set(id)
		tt.Frame()
		l, _ := lookByID(id)
		th := l.theme()
		if want := th.Resolve(th.Background); bg != want {
			t.Errorf("%s: the window's background is %v, want %v", id, bg, want)
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if o := tt.OwnedWrites(); len(o) > 0 {
		t.Errorf("signals written while the view is made: %v", o)
	}
}
