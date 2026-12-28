//go:build testbuild

package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// Workspaces that share a window take turns in it: the window's title
// follows, the one that doesn't show reads no folder, and one that leaves
// gets a window while the other keeps its own.
func TestWorkspacesInWindow(t *testing.T) {
	notes, _ := planFolder(t)
	dir := t.TempDir()
	g := newGroup(nil)
	g.show = showWindow
	var a, b *workspace
	var win *mygo.Window
	// title waits for the window to name the document of want.
	title := func(want string) {
		t.Helper()
		got := ""
		for range 200 {
			mygo.RunOnMain(func() { got = a.title })
			if got == want+" - "+titleName() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Errorf("the title is %q, want that of %s", got, want)
	}
	mygo.RunOnMain(func() { // where t.Fatal would end the event loop
		g.displays = displaysKey(mygo.Screen.Displays())
		a = g.newWorkspace()
		a.add(testNote(t, filepath.Join(dir, "a.txt"), "a"), false)
		showWindow(a, nil, 0, 0)
		win = a.win
	})
	title("a.txt")
	mygo.RunOnMain(func() {
		b = a.newSpace()
		b.add(testNote(t, filepath.Join(dir, "b.txt"), "b"), true)
	})
	title("b.txt")
	mygo.RunOnMain(func() { g.focus(a) })
	title("a.txt")
	mygo.RunOnMain(func() { g.focus(b) })
	title("b.txt")
	work, landed := make(chan struct{}), make(chan struct{})
	mygo.RunOnMain(func() {
		x := b.explorer()
		x.root, x.shown = notes, true
		g.focus(a)
		x.refresh()
		if x.mount != nil || len(x.dirs) != 0 {
			t.Errorf("a workspace that doesn't show reads %d folders", len(x.dirs))
		}
		if o := workspaceOf(win); notepad != nil && o != a {
			t.Error("the menus act on a workspace that doesn't show")
		}

		b.moveToOwnWindow(b.cascade())
		if b.win == nil || b.win == win || a.win != win || !win.IsVisible() {
			t.Error("the workspace that left has no window of its own")
		}
		own := b.win
		a.newSpace().dispose()
		if a.win != win || !win.IsVisible() {
			t.Error("closing a workspace closed the window of another")
		}
		s := a.newSpace()
		s.active().setText("draft") // merging closes one that holds nothing
		s.setSticky(true)
		note := s.win
		if note == win || s.shared() || !a.fronts() {
			t.Error("the note took the window of the workspace beside it")
		}
		s.setSticky(false)
		if s.win != win || !s.fronts() {
			t.Error("the note did not go back to its window")
		}

		// Let go over another window, it joins that one; its own closes.
		own.SetBounds(mygo.Rectangle{X: 900, Y: 100, Width: 500, Height: 400})
		win.SetBounds(mygo.Rectangle{X: 100, Y: 100, Width: 500, Height: 400})
		s.tearSpace(mygo.Point{X: 1000, Y: 200})
		if s.win != own || !s.fronts() || a.shared() {
			t.Error("the workspace did not join the window it was let go over")
		}
		// A window showing a dialog stays, and so does what runs for a
		// workspace whose window goes.
		closeDialog := holdDialog(own)
		a.mergeWindows()
		if b.win != own || s.win != own {
			t.Error("merging closed a window that shows a dialog")
		}
		closeDialog()
		s.explorer().async(func() func() {
			<-work
			return func() { close(landed) }
		})
		a.mergeWindows()
		if b.win != win || s.win != win || !a.fronts() || len(g.frames()) != 1 {
			t.Error("the windows did not merge")
		}
		if len(g.windows) != 3 {
			t.Errorf("%d workspaces after merging, want 3", len(g.windows))
		}
	})
	close(work)
	select {
	case <-landed:
	case <-time.After(5 * time.Second):
		t.Error("work begun in a window that closed never came back")
	}
	mygo.RunOnMain(func() { win.Destroy() })
}
