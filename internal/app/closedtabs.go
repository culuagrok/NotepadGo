package app

import (
	"path/filepath"
	"slices"

	"notepad/internal/textfile"
)

// Reopen Closed Tab brings back the tabs closed, the last first, with
// their undo history and the changes they were closed without saving. They
// are kept in memory only: quitting forgets them.

const reopenClosedLabel = "Reopen Closed Tab"

const (
	maxClosedTabs  = 20
	maxClosedBytes = 64 << 20 // of text in all
)

// closedTab is a tab that was closed, and where it was.
type closedTab struct {
	n      *note
	w      *workspace // its window, which may be gone
	at     int        // its index there
	sticky bool       // it was a sticky note, with this look and place
	pinned bool
	color  string
	places []place
}

// rememberClosed keeps n, whose tab at index at of w closes.
func (w *workspace) rememberClosed(n *note, at int) {
	if n.path == "" && n.code.Buffer.Len() == 0 {
		return // an empty document has nothing to bring back
	}
	g := w.group()
	ct := closedTab{n: n, w: w, at: at, sticky: w.sticky}
	if w.sticky {
		w.keepPlace()
		ct.pinned, ct.color, ct.places = w.pinned, w.color, slices.Clone(w.places)
	}
	g.closedTabs = append(g.closedTabs, ct)
	size := 0
	for i := len(g.closedTabs) - 1; i >= 0; i-- {
		size += g.closedTabs[i].n.code.Buffer.Len()
		// The last one closed stays, however large.
		if i < len(g.closedTabs)-1 && (size > maxClosedBytes || len(g.closedTabs)-i > maxClosedTabs) {
			g.closedTabs = slices.Delete(g.closedTabs, 0, i+1)
			break
		}
	}
}

// reopenClosed shows the tab closed last again: where it was, when its
// window is open, else in w; a sticky note that closed as a new one.
func (w *workspace) reopenClosed() {
	g := w.group()
	if len(g.closedTabs) == 0 {
		return
	}
	w.reopenTab(g.closedTabs[len(g.closedTabs)-1].n)
}

// Another tab can close while Explorer is busy. Retry the same note,
// provided it is still in the history.
func (w *workspace) reopenTab(n *note) {
	g := w.group()
	i := slices.IndexFunc(g.closedTabs, func(ct closedTab) bool { return ct.n == n })
	if i < 0 || w.closed {
		return
	}
	if n.path != "" && g.waits(n.path, func() { w.later(func() { w.reopenTab(n) }) }) {
		return
	}
	ct := g.closedTabs[i]
	g.closedTabs = slices.Delete(g.closedTabs, i, i+1)
	if n.path != "" {
		if o, open := g.find(n.path); open != nil {
			// The file was opened again since. Only what the closed tab had
			// unsaved is not there: it comes back as a copy.
			if !n.edited {
				o.choose(open)
				o.show()
				return
			}
			c := newNote("", untitledFile(), textfile.Stamp{})
			c.name = copyName(g, filepath.Base(n.path))
			c.setText(n.text())
			c.encoding, c.lineEnding, c.preview, c.paper, c.backgrounds = n.encoding, n.lineEnding, n.preview, n.paper, n.backgrounds
			c.updateEdited()
			n = c
		}
	} else if g.untitledTaken(n.name) {
		n.name = w.untitledName()
	}
	gone := !slices.Contains(g.windows, ct.w)
	if ct.sticky && gone {
		nw := g.newWorkspace()
		nw.sticky, nw.pinned, nw.color, nw.places = true, ct.pinned, ct.color, ct.places
		nw.add(n, false)
		g.focus(nw)
		if g.show != nil {
			if len(nw.places) > 0 {
				g.show(nw, nil, 0, 0)
			} else {
				g.show(nw, w.cascade(), stickyWidth, stickyHeight)
			}
		}
		g.touch()
		return
	}
	dst, at := ct.w, ct.at
	if gone || dst.sticky && !ct.sticky {
		dst = w
		if w.sticky {
			if dst = g.desk(); dst == nil {
				dst = g.newDesk()
			}
		}
		at = len(dst.notes)
	}
	dst.place(n, true, at)
	if dst != w {
		dst.show()
	}
	if dst.win != nil {
		dst.checkDisk() // the file may have changed meanwhile
	}
}

// show brings the window of w to the front, showing w.
func (w *workspace) show() {
	w.group().focus(w)
	if w.win != nil {
		w.win.Show()
		w.win.Focus()
	}
}

// copyName names an untitled copy of the unsaved text of a file.
func copyName(g *group, file string) string {
	name := file + " (unsaved copy)"
	for g.untitledTaken(name) {
		name += "+"
	}
	return name
}
