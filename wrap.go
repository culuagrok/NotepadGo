package main

// Word wrap, as Notepad++'s View > Word Wrap: one setting for every tab,
// toggled with Alt+Z, that the session keeps. Until it is first toggled,
// Markdown files wrap and the others don't; the menu item is checked
// when the tab shown wraps.

// wraps reports whether n wraps its lines.
func (w *workspace) wraps(n *note) bool {
	if w != nil && w.wrap != nil {
		return *w.wrap
	}
	return n != nil && isMarkdown(n.path)
}

// toggleWrap turns word wrap on, in every tab, when the tab shown does
// not wrap, else off.
func (w *workspace) toggleWrap() {
	on := !w.wraps(w.active())
	w.wrap = &on
	syncMenus(w.active())
	w.touch()
	w.redraw()
}
