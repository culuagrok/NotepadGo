package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The editor's overlay receives secondary clicks above embedded blocks.
// While the pointer is over a row, also offer its actions in the editor
// context menu. Leaving the row or replacing the block removes them.
type subscriptionHover struct {
	code      *editor.State
	prev      func(*ui.Menu)
	active    *byte
	menu      func(*ui.Menu)
	installed bool
	clearing  bool
}

func newSubscriptionHover(code *editor.State) *subscriptionHover {
	return &subscriptionHover{code: code, prev: code.ContextMenu}
}

func (h *subscriptionHover) dispatch(m *ui.Menu) {
	if h.menu != nil {
		h.menu(m)
		if h.prev != nil {
			m.Separator()
			h.prev(m)
		}
		return
	}
	if h.prev != nil {
		h.prev(m)
	}
}

func (h *subscriptionHover) uninstall() {
	if !h.installed {
		return
	}
	h.installed = false
	h.code.ContextMenu = h.prev
	h.code.Refresh()
}

func (h *subscriptionHover) bind(el ui.Element, menu func(*ui.Menu)) {
	if h == nil {
		return
	}
	id := new(byte)
	post := ui.Current().Post
	clearHover := func(immediate bool) {
		if h.active != id {
			return
		}
		h.active = nil
		h.menu = nil
		if immediate || post == nil {
			h.uninstall()
			return
		}
		if h.clearing {
			return
		}
		h.clearing = true
		post(func() {
			h.clearing = false
			if h.active == nil {
				h.uninstall()
			}
		})
	}
	el.OnHover(func(in bool) {
		if !in {
			clearHover(false)
			return
		}
		h.active = id
		h.menu = menu
		if !h.installed {
			h.installed = true
			h.code.ContextMenu = h.dispatch
			h.code.Refresh()
		}
	})
	ui.OnCleanup(func() { clearHover(true) })
}
