package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/textfile"
)

// watchInterval is how often the files of the open tabs are looked at,
// so that a change another program makes shows while the window is in
// front too.
const watchInterval = 2 * time.Second

// What the notice over a tab says after a merge.
const (
	mergedNotice      = "Another program changed this file. Its changes are merged with yours, not yet saved. Undo takes the merge back."
	mergedSavedNotice = "Another program changed this file. Its changes were merged with yours, and saved."
	markedNotice      = "%d %s clash. Each shows yours between %s and %s, then the file's up to %s: keep what you want, delete the marker lines, then save."
)

// watchFiles looks at the files of every window's tabs every
// watchInterval, until the app quits.
func (g *group) watchFiles() {
	go func() {
		tick := time.NewTicker(watchInterval)
		defer tick.Stop()
		for range tick.C {
			mygo.RunOnMain(func() {
				if g.quitting {
					return
				}
				for _, w := range g.windows {
					if !w.closed && w.win != nil {
						w.checkDisk()
					}
				}
			})
		}
	}()
}

// diskProbe is what a tab's file was last known to be, and what it is.
type diskProbe struct {
	n    *note
	path string
	st   textfile.Stamp // known: n.known() when the probe began
	enc  string

	gone    bool
	changed bool
	f       textfile.File  // the file, read again when it changed
	newSt   textfile.Stamp // and its stamp
	err     error
}

// diskProbes lists the tabs whose files to look at.
func (w *workspace) diskProbes() []diskProbe {
	var probes []diskProbe
	for _, n := range w.notes {
		if n.path != "" && !n.saving {
			probes = append(probes, diskProbe{n: n, path: n.path, st: n.known(), enc: n.saved.Encoding})
		}
	}
	return probes
}

// probeDisk looks at the files of probes, reading again those that
// changed. Off the main thread.
func probeDisk(probes []diskProbe) []diskProbe {
	for i := range probes {
		p := &probes[i]
		info, err := os.Stat(p.path)
		p.gone = errors.Is(err, fs.ErrNotExist)
		p.changed = err == nil && textfile.StampOf(info) != p.st
		if p.changed {
			p.f, p.newSt, p.err = textfile.Load(p.path, p.enc)
			// A file still being written is taken at the next look.
			if p.err == nil && textfile.ChangedOnDisk(p.path, p.newSt) {
				p.changed = false
			}
		}
	}
	return probes
}

// applyDisk follows what probeDisk found: a file another program changed
// is read again into a tab without unsaved changes, and merged into one
// with them (takeDisk).
func (w *workspace) applyDisk(probes []diskProbe) {
	for _, p := range probes {
		n := p.n
		if n.path != p.path || n.saving || n.known() != p.st || w.indexOf(n) < 0 {
			continue // it changed meanwhile
		}
		if n.missing != p.gone {
			n.missing = p.gone
			n.touchView()
		}
		if !p.changed || p.err != nil {
			continue
		}
		n.syncText()
		if !n.edited {
			n.load(p.f, p.newSt)
			n.changed()
			continue
		}
		n.takeDisk(p.f, p.newSt)
	}
}

// known is the stamp n's file was last seen with: in conflict, the
// version that clashes.
func (n *note) known() textfile.Stamp {
	if n.conflict && n.diskStamp != (textfile.Stamp{}) {
		return n.diskStamp
	}
	return n.stamp
}

// takeDisk takes in f, which another program wrote to n's file, stamped
// st, while n has unsaved changes. When none of its changes clash with
// n's, they are merged into the editor, as one step of undo, and it
// reports true; else n is in conflict until the user chooses.
func (n *note) takeDisk(f textfile.File, st textfile.Stamp) bool {
	n.syncText()
	if !n.baseLost {
		if m := textfile.Merge(n.saved.Text, n.text(), f.Text); m.Conflicts == 0 {
			n.applyMerge(m, f, st)
			if n.edited {
				n.notice = mergedNotice
			}
			n.touchView()
			return true
		}
	}
	n.conflict, n.disk, n.diskStamp = true, f, st
	n.touchView()
	return false
}

// mergeMarked merges the version of the file that clashes into the
// editor, as the Merge button does: the parts that clash hold both
// versions between conflict markers, for the user to settle.
func (n *note) mergeMarked() {
	if !n.conflict {
		return
	}
	n.syncText()
	var m textfile.Merged
	if n.baseLost {
		m = textfile.Compare(n.text(), n.disk.Text)
	} else {
		m = textfile.Merge(n.saved.Text, n.text(), n.disk.Text)
	}
	n.applyMerge(m, n.disk, n.diskStamp)
	switch {
	case m.Conflicts == 1:
		n.notice = fmt.Sprintf(markedNotice, 1, "part", textfile.MarkerMine, textfile.MarkerSep, textfile.MarkerTheirs)
	case m.Conflicts > 1:
		n.notice = fmt.Sprintf(markedNotice, m.Conflicts, "parts", textfile.MarkerMine, textfile.MarkerSep, textfile.MarkerTheirs)
	default:
		n.notice = mergedNotice
	}
	n.touchView()
}

// applyMerge makes f, stamped st, what n's file has, and edits the editor
// as m says, as one step of undo.
func (n *note) applyMerge(m textfile.Merged, f textfile.File, st textfile.Stamp) {
	n.saved, n.stamp = f, st
	n.savedInBuf = false
	n.conflict, n.missing, n.baseLost = false, false, false
	n.disk, n.diskStamp = textfile.File{}, textfile.Stamp{}
	if len(m.Edits) > 0 {
		edits := make([]editor.Edit, len(m.Edits))
		for i, e := range m.Edits {
			edits[i] = editor.Edit{Start: e.Start, End: e.End, Text: e.Text}
		}
		n.code.Buffer.Edit(edits...)
	}
	if m.Text == f.Text {
		n.code.Buffer.MarkSaved()
		n.savedInBuf = true
	}
	n.syncText()
	n.changed()
}

// askClash asks what to do when saving n finds that another program
// changed its file in a way that clashes with n's changes, and calls done,
// when not nil, with whether n was saved.
func (w *workspace) askClash(n *note, done func(ok bool)) {
	name := n.title()
	go func() {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: w.win, Type: mygo.MessageWarning, Buttons: []string{"Merge", "Keep Mine", "Save As…", "Cancel"}, CancelButton: 3,
			Message: fmt.Sprintf("Another program changed “%s”, and some of its changes clash with yours.", name),
			Detail:  "Merge marks the parts that clash in the text, for you to settle before saving. Keep Mine overwrites the file with your version. Save As keeps both files.",
		})
		choice := -1
		if err == nil {
			choice = r.Button
		}
		w.later(func() {
			switch choice {
			case 0:
				n.mergeMarked()
			case 1:
				w.save(n, saveAnyway, done)
				return
			case 2:
				w.save(n, saveAs, done)
				return
			}
			if done != nil {
				done(false)
			}
		})
	}()
}
