package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Alternate line colors (View > Alternate Line Colors) tint odd and even
// lines, as numbered from 1, so long rows, logs and tables are easier to
// follow. The editor checks every LineBackground for each row it paints,
// so only a window of lines around the view and the caret is striped, and
// the window moves as they come near its edges.
const (
	stripeMargin = 600 // lines striped past the view on each side
	stripeSlack  = 200 // how near an edge the view comes before the window moves
)

// stripeColors are the fills of odd and even lines; zero: none.
type stripeColors struct{ odd, even s.Color }

func (c stripeColors) none() bool { return c.odd.A == 0 && c.even.A == 0 }

// lineStripes is the window of stripes a note's editor shows.
type lineStripes struct {
	colors      stripeColors
	first, last int // the lines striped; last < first: none
	bgs         []editor.LineBackground
}

// autoStripe is the "auto" line color: a light tint of the theme's
// accent, which tells the stripes apart from the gray of the active line.
var autoStripe = s.Palette.Accent.Alpha(0.08)

// stripeColor reads a color setting: "" none, "auto" autoStripe, or a hex
// color, as #RRGGBB or #RRGGBBAA.
func stripeColor(v string) s.Color {
	switch v {
	case "":
		return s.Color{}
	case "auto":
		return autoStripe
	}
	c, err := s.ParseHex(v)
	if err != nil {
		return s.Color{}
	}
	return c
}

// stripeColors are the line colors of View > Alternate Line Colors, or
// none while it is off.
func (g *group) stripeColors() stripeColors {
	if g == nil || !g.lineStripes {
		return stripeColors{}
	}
	return stripeColors{odd: stripeColor(g.oddLineColor), even: stripeColor(g.evenLineColor)}
}

// toggleLineStripes turns alternate line colors on or off in every window.
func (w *workspace) toggleLineStripes() {
	g := w.group()
	g.lineStripes = !g.lineStripes
	syncMenus(w.active())
	g.touch()
	g.redraw()
}

// setStripeColors gives n's editor the stripes of c, at once.
func (n *note) setStripeColors(c stripeColors) {
	if n.stripes.colors == c {
		return
	}
	n.stripes.colors = c
	n.stripes.first, n.stripes.last = 0, -1
	n.syncStripes(-1)
}

// syncStripes moves the window of stripes to the lines the editor showed
// in its last frame and to caret's line (-1: none), when they come near
// its edges or the colors changed.
func (n *note) syncStripes(caret int) {
	st := &n.stripes
	if st.colors.none() {
		if st.bgs != nil {
			st.bgs, st.first, st.last = nil, 0, -1
			n.composeLineBackgrounds()
			n.code.Refresh()
		}
		return
	}
	lo, hi := n.code.VisibleLines()
	if caret >= 0 {
		lo, hi = min(lo, caret), max(hi, caret)
	}
	if st.last >= st.first && (st.first == 0 || lo-st.first >= stripeSlack) && st.last-hi >= stripeSlack {
		return
	}
	count := 1
	if n.code.Buffer != nil {
		count = n.code.Buffer.LineCount()
	}
	st.first = max(0, lo-stripeMargin)
	st.last = max(st.first, min(hi+stripeMargin, count+stripeSlack))
	st.bgs = stripeWindow(st.colors, st.first, st.last)
	n.composeLineBackgrounds()
	n.code.Refresh()
}

// stripeWindow fills lines first to last, from 0, in the colors of c.
func stripeWindow(c stripeColors, first, last int) []editor.LineBackground {
	out := make([]editor.LineBackground, 0, last-first+1)
	for line := first; line <= last; line++ {
		col := c.even
		if line%2 == 0 { // line 1, 3, 5… as numbered
			col = c.odd
		}
		if col.A > 0 {
			out = append(out, editor.LineBackground{First: line, Last: line, Color: col})
		}
	}
	return out
}

// followStripes keeps the stripes around the caret, as a jump to a line
// or a search moves it far from the lines shown.
func (n *note) followStripes() {
	ui.Effect(func() {
		head := n.code.Selection().Head
		ui.Untrack(func() struct{} {
			if !n.stripes.colors.none() && n.code.Buffer != nil {
				n.syncStripes(n.code.Buffer.Pos(head).Line)
			}
			return struct{}{}
		})
	})
}

// composeLineBackgrounds gives the editor the stripes, under the fills of
// the live preview's code blocks.
func (n *note) composeLineBackgrounds() {
	if len(n.stripes.bgs) == 0 && len(n.liveLines) == 0 {
		n.code.LineBackgrounds = nil
		return
	}
	out := make([]editor.LineBackground, 0, len(n.stripes.bgs)+len(n.liveLines))
	out = append(append(out, n.stripes.bgs...), n.liveLines...)
	n.code.LineBackgrounds = out
}
