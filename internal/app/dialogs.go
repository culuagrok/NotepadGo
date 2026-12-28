package app

import (
	"sync"

	"github.com/egoist/mygo"
)

// The dialogs of the system are shown through these, which count those of
// each window: a window has to stay while it shows one (asks).

var dialogs = struct {
	sync.Mutex
	of map[*mygo.Window]int
}{of: map[*mygo.Window]int{}}

// holdDialog counts a dialog of win until the function it returns is called.
func holdDialog(win *mygo.Window) func() {
	if win == nil {
		return func() {}
	}
	dialogs.Lock()
	dialogs.of[win]++
	dialogs.Unlock()
	return func() {
		dialogs.Lock()
		if dialogs.of[win]--; dialogs.of[win] <= 0 {
			delete(dialogs.of, win)
		}
		dialogs.Unlock()
	}
}

// showsDialog reports whether win shows a dialog.
func showsDialog(win *mygo.Window) bool {
	dialogs.Lock()
	defer dialogs.Unlock()
	return dialogs.of[win] > 0
}

func messageDialog(o mygo.MessageOptions) (mygo.MessageResult, error) {
	defer holdDialog(o.Parent)()
	return mygo.Dialog.Message(o)
}

func openPicker(o mygo.OpenDialogOptions) ([]string, error) {
	defer holdDialog(o.Parent)()
	return mygo.Dialog.Open(o)
}

func savePicker(o mygo.SaveDialogOptions) (string, error) {
	defer holdDialog(o.Parent)()
	return mygo.Dialog.Save(o)
}
