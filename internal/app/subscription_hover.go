package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The editor's overlay receives secondary clicks above embedded blocks.
// While the pointer is over a row, also offer its actions in the editor
// context menu. Leaving the row or replacing the block removes them.
type subscriptionHover struct {
	code   *editor.State
	prev   func(*ui.Menu)
	active *byte
}

func newSubscriptionHover(code *editor.State) *subscriptionHover {
	return &subscriptionHover{code: code, prev: code.ContextMenu}
}

func (h *subscriptionHover) bind(el ui.Element, menu func(*ui.Menu)) {
	if h == nil {
		return
	}
	id := new(byte)
	clear := func() {
		if h.active == id {
			h.active = nil
			h.code.ContextMenu = h.prev
			h.code.Refresh()
		}
	}
	el.OnHover(func(in bool) {
		if !in {
			clear()
			return
		}
		h.active = id
		h.code.ContextMenu = func(m *ui.Menu) {
			menu(m)
			if h.prev != nil {
				m.Separator()
				h.prev(m)
			}
		}
		h.code.Refresh()
	})
	ui.OnCleanup(clear)
}
