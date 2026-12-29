package app

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"path/filepath"
	"unicode/utf8"
	"unsafe"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"notepad/internal/textfile"
)

// newID returns a random id for a tab, which names its backup.
func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// note is the document of a tab: its file, its text and the editor that
// edits it, with the tab's find panel and preview. Main thread only.
type note struct {
	ws   *workspace // the workspace that shows it; nil in tests
	id   string     // stable id, which names its backup in the session
	path string     // the file, "" for an untitled document
	name string     // the name of an untitled document, as "Untitled 2"

	cachedText string // lazily materialized editor text for textVer
	textVer    uint64 // buffer version cachedText holds
	savedInBuf bool   // Buffer's saved rope matches saved.Text
	encoding   string // the encoding it is saved in, an id of textfile.Encodings
	lineEnding string // the line ending it is saved with, an id of textfile.LineEndings
	rev        uint64 // counts changes of text, for the session's backups

	saved     textfile.File  // what the file has, as last read or written
	stamp     textfile.Stamp // the file's, as last read or written
	edited    bool           // the content differs from saved
	conflict  bool           // another program changed the file in a way that clashes with the unsaved changes
	disk      textfile.File  // in conflict: the file as the other program left it
	diskStamp textfile.Stamp // and its stamp
	baseLost  bool           // in conflict: what the file had before both changes is not known, as after a restart
	notice    string         // what a merge with the file did, shown over the text until saved or dismissed
	missing   bool           // the file was deleted
	closing   bool           // asking whether to save before the tab closes
	saving    bool           // a save is under way

	code   *editor.State
	chordK bool   // Ctrl+K was pressed: the next key ends a chord
	seen   uint64 // the buffer's version text was taken from
	shown  string // the path the highlighting was chosen for

	find             findPanel // the Find and Replace panel
	paper            bool      // notebook appearance, independent of the document's content
	settingsOpen     bool      // settings are visible in this tab
	movingBackground bool      // drag the background instead of selecting text
	backgrounds      backgroundSet

	subDialog *subscriptionDialog
	accDialog *accountDialog
	// taskDialog adds and edits rows of task trackers.
	taskDialog *taskDialog
	// kanbanDialog adds and edits cards of kanban boards.
	kanbanDialog *kanbanDialog
	// kanbanDrag follows a card dragged on its kanban boards.
	kanbanDrag *kanbanDrag
	// showDoneTasks lists finished tasks under task trackers.
	showDoneTasks bool
	// subSummaryHidden hides the totals under subscription trackers' titles.
	subSummaryHidden bool
	preview          bool                    // the Markdown live preview shows
	peakDetails      bool                    // peak-hours cards show their schedule, not only the rate
	md               markdown.Options        // how the live preview draws tables and pictures
	mdDoc            *parser.Document        // the text parsed, for the live preview
	mdBuf            *editor.Buffer          // the buffer mdDoc was parsed from
	mdDocVer         uint64                  // the buffer version mdDoc holds
	mdSrc            string                  // the flat source mdDoc holds
	mdLines          lineIndex               // newline offsets of mdSrc
	liveTick         *ui.Signal[uint64]      // counts live-preview timer and snooze refreshes
	post             func(func())            // runs a function on the main thread, once the editor shows
	liveLines        []editor.LineBackground // the live preview's fills of code blocks
	stripes          lineStripes             // View > Alternate Line Colors (stripes.go)
	width            ui.Reader[ui.Size]      // the size of the editor, as last laid out

	// The editor shows in one window at a time, its state bound to the
	// window it was made in: a window that comes to show n while another
	// still does, as a tab moves to another window or a sticky note
	// becomes a window again, waits until that one lets it go (body).
	holder *byte              // the place that shows the editor; nil: none
	freed  *ui.Signal[uint64] // counts the times a place let it go

	// ver counts the changes of what the window shows of n: its name, its
	// text, whether it is edited, its encoding and line ending, its preview.
	// The bindings showing them read it (touchView).
	ver *ui.Signal[uint64]
	// charVer counts text edits that do not change edited state, so the
	// status bar's character counter updates without waking unrelated views.
	charVer *ui.Signal[uint64]

	runeValid   bool
	runeBuf     *editor.Buffer
	runeVer     uint64
	runes       int
	runeChunks  []runeChunk
	runeScratch []string
}

type runeChunk struct {
	s     string
	runes int
}

// newNote returns the note of a file read from path, or of an untitled
// document when path is "".
func newNote(path string, f textfile.File, st textfile.Stamp) *note {
	n := &note{id: newID(), path: path, saved: f, savedInBuf: true, stamp: st, preview: isMarkdown(path),
		ver: ui.NewSignal[uint64](0), charVer: ui.NewSignal[uint64](0), freed: ui.NewSignal[uint64](0), liveTick: ui.NewSignal[uint64](0)}
	n.cachedText, n.encoding, n.lineEnding = f.Text, f.Encoding, f.EOL
	n.code = newEditor(f.Text)
	n.seen = n.code.Buffer.Version()
	n.textVer = n.seen
	n.code.RenderFindBar = n.renderFindBar
	n.find = newFindPanel()
	return n
}

// inc is the next count of a version signal.
func inc(v uint64) uint64 { return v + 1 }

// touchView shows the changes of n: its tab, the window's title and the
// status bar follow.
func (n *note) touchView() {
	n.ver.Update(inc)
	n.ws.invalidate()
}

// touchLive refreshes n's Markdown live preview without rebuilding unrelated
// note views such as tabs, title or status bar.
func (n *note) touchLive() {
	if n.kanbanDrag.hold() {
		return
	}
	if n.liveTick != nil {
		n.liveTick.Update(inc)
	}
	n.ws.invalidate()
}

// untitledFile is the content of a new document.
func untitledFile() textfile.File {
	return textfile.File{Encoding: textfile.DefaultEncoding, EOL: textfile.DefaultLineEnding()}
}

// text returns the editor's current text, flattening the buffer lazily and
// caching the result for the current buffer version.
func (n *note) text() string {
	b := n.code.Buffer
	v := b.Version()
	if n.textVer != v {
		if n.mdDoc != nil && n.mdBuf == b && n.mdDocVer == v {
			n.cachedText = n.mdSrc
		} else {
			n.cachedText = b.String()
		}
		n.textVer = v
	}
	return n.cachedText
}

// runeCount returns the UTF-8 character count of n's buffer, scanning only
// the rope chunks that changed since the previous count.
func (n *note) runeCount() int {
	b := n.code.Buffer
	ver := b.Version()
	if n.runeValid && n.runeBuf == b && n.runeVer == ver {
		return n.runes
	}
	snap := b.Snapshot()
	cur := n.runeScratch[:0]
	snap.Chunks(0, snap.Len(), func(s string) bool {
		cur = append(cur, s)
		return true
	})
	n.runeScratch = cur
	if !n.runeValid || n.runeBuf != b {
		total := 0
		next := make([]runeChunk, len(cur))
		for i, s := range cur {
			rc := utf8.RuneCountInString(s)
			next[i] = runeChunk{s: s, runes: rc}
			total += rc
		}
		n.runeChunks = next
		n.runes = total
		n.runeBuf = b
		n.runeVer = ver
		n.runeValid = true
		clear(cur)
		return total
	}
	sameStr := func(a, b string) bool {
		return len(a) == len(b) && (len(a) == 0 || unsafe.StringData(a) == unsafe.StringData(b))
	}
	prev := n.runeChunks
	pre := 0
	for pre < len(prev) && pre < len(cur) && sameStr(prev[pre].s, cur[pre]) {
		pre++
	}
	suf := 0
	for suf < len(prev)-pre && suf < len(cur)-pre && sameStr(prev[len(prev)-1-suf].s, cur[len(cur)-1-suf]) {
		suf++
	}
	oldMid := 0
	for i := pre; i < len(prev)-suf; i++ {
		oldMid += prev[i].runes
	}
	midLen := len(cur) - pre - suf
	totalChunks := len(cur)
	if totalChunks > cap(prev) {
		next := make([]runeChunk, totalChunks)
		copy(next, prev[:pre])
		copy(next[pre+midLen:], prev[len(prev)-suf:])
		prev = next
	} else {
		oldLen := len(prev)
		if totalChunks > oldLen {
			prev = prev[:totalChunks]
			copy(prev[pre+midLen:], prev[oldLen-suf:oldLen])
		} else {
			copy(prev[pre+midLen:], prev[oldLen-suf:oldLen])
			clear(prev[totalChunks:oldLen])
			prev = prev[:totalChunks]
		}
	}
	newMid := 0
	for i := range midLen {
		s := cur[pre+i]
		rc := utf8.RuneCountInString(s)
		prev[pre+i] = runeChunk{s: s, runes: rc}
		newMid += rc
	}
	n.runeChunks = prev
	n.runes = n.runes - oldMid + newMid
	n.runeVer = ver
	clear(cur)
	return n.runes
}

// content is what saving n writes.
func (n *note) content() textfile.File {
	return textfile.File{Text: n.text(), Encoding: n.encoding, EOL: n.lineEnding}
}

// title is the name the tab and the window show.
func (n *note) title() string {
	if n.path != "" {
		return filepath.Base(n.path)
	}
	return n.name
}

// updateEdited compares the content with what the file has, so that
// undoing back to it leaves n unedited, using the buffer's persistent rope
// when its saved snapshot matches n.saved.Text.
func (n *note) updateEdited() {
	if n.encoding != n.saved.Encoding || n.lineEnding != n.saved.EOL {
		n.edited = true
		return
	}
	if n.savedInBuf {
		n.edited = n.code.Buffer.Modified()
		return
	}
	n.edited = n.code.Buffer.Len() != len(n.saved.Text) || n.text() != n.saved.Text
}

// load makes f, read from n's file, the content, as reverting does.
func (n *note) load(f textfile.File, st textfile.Stamp) {
	n.setText(f.Text)
	n.encoding, n.lineEnding = f.Encoding, f.EOL
	n.saved, n.savedInBuf, n.stamp = f, true, st
	n.conflict, n.missing, n.baseLost, n.notice = false, false, false, ""
	n.disk, n.diskStamp = textfile.File{}, textfile.Stamp{}
	n.updateEdited()
}

// changed follows a change of n's content made outside the editor.
func (n *note) changed() {
	n.updateEdited()
	syncMenus(n)
	n.ws.touch()
	n.touchView()
}

// setEncoding saves the document in another encoding from now on, which
// edits it.
func (n *note) setEncoding(id string) {
	n.encoding = id
	n.changed()
}

// setLineEnding saves the document with another line ending from now on,
// which edits it. Text is kept with "\n" breaks, so nothing else changes.
func (n *note) setLineEnding(id string) {
	n.lineEnding = id
	n.changed()
}

// reopenWithEncoding reads the document's file again, decoded with another
// encoding, dropping unsaved changes.
func (n *note) reopenWithEncoding(id string) {
	if n.path == "" {
		return
	}
	f, st, err := textfile.Load(n.path, id)
	if err != nil {
		log.Println("reopen with encoding:", err)
		n.ws.showError(fmt.Sprintf("“%s” could not be read as %s.", n.title(), textfile.EncodingByID(id).Label), err)
		return
	}
	n.load(f, st)
	n.changed()
}

// togglePreview turns the Markdown live preview of n on or off.
func (n *note) togglePreview() {
	n.preview = !n.preview
	syncMenus(n)
	n.ws.touch()
	n.touchView()
}

// view makes the document of the tab shown: the editor, the find panel
// and the status bar, which follow n as it changes.
func (n *note) view() {
	ui.Show(func() bool { n.ver.Get(); return n.conflict }, func() {
		ui.Row().Style(s.Padding(10), s.Gap(8), s.Background(s.Palette.Warning.Alpha(0.15))).Children(func() {
			ui.Text(func() string {
				n.ver.Get()
				if n.baseLost {
					return "This file is not as it was when your unsaved changes were kept: another program changed it, or saving it was cut short. Merge marks where the two differ."
				}
				return "Another program changed this file, and some of its changes clash with yours. Merge marks the parts that clash."
			}).Style(s.Grow(1))
			ui.Button("Revert").Tooltip("Drop your changes and take the file's").OnClick(func() {
				if n.ws != nil {
					n.ws.revertNow(n)
				}
			})
			ui.Button("Save As…").Tooltip("Save your version as another file").OnClick(func() {
				if n.ws != nil {
					n.ws.save(n, saveAs, nil)
				}
			})
			ui.Button("Keep Mine").Tooltip("Overwrite the file with your version").OnClick(func() {
				if n.ws != nil {
					n.ws.save(n, saveAnyway, nil)
				}
			})
			ui.PrimaryButton("Merge").Tooltip("Merge the file's changes into yours, marking the parts that clash").OnClick(n.mergeMarked)
		})
	})
	ui.Show(func() bool { n.ver.Get(); return n.notice != "" && !n.conflict }, func() {
		ui.Row().Style(s.Padding(10), s.Gap(8), s.Background(s.Palette.Accent.Alpha(0.12))).Children(func() {
			ui.Text(func() string { n.ver.Get(); return n.notice }).Style(s.Grow(1))
			ui.Button("OK").Tooltip("Hide this notice").OnClick(func() {
				n.notice = ""
				n.touchView()
			})
		})
	})
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(n.docView)
		ui.DynamicOn(func() backgroundGroup {
			n.ver.Get()
			if !n.settingsOpen || n.ws == nil {
				return ""
			}
			n.ws.ver.Get()
			return n.backgroundGroup()
		}, func(k backgroundGroup) {
			if k != "" {
				n.settingsPanel(k)
			}
		})
	})
	n.findPanelView()
	// A sticky note shows only the text.
	ui.Show(func() bool {
		if n.ws == nil {
			return true
		}
		n.ws.ver.Get()
		return !n.ws.sticky
	}, n.statusBar)
}

// statusBar makes the status bar of n: its length, selections, line
// endings, encoding, whether it is saved, and the zoom.
func (n *note) statusBar() {
	muted := s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(s.Padding(4, 10), s.Gap(16)).Children(func() {
		ui.Text(func() string {
			n.ver.Get()
			if n.charVer != nil {
				n.charVer.Get()
			}
			return fmt.Sprintf("%d characters", n.runeCount())
		}).Style(muted, s.Grow(1))
		ui.Show(func() bool { n.ver.Get(); return n.paper }, func() {
			ui.ButtonBase().Label("Paper settings").Tooltip("Paper settings").KeepFocus().
				Children(func() { ui.Text("Paper").Style(s.FontSize(12), s.TextColor(s.Palette.Accent)) }).
				OnClick(func() { n.setPaper(true, !n.settingsOpen) })
		})
		ui.Show(func() bool { return len(n.code.Selections()) > 1 }, func() {
			ui.Text(func() string { return fmt.Sprintf("%d selections", len(n.code.Selections())) }).Style(muted)
		})
		ui.Text(func() string { n.ver.Get(); return textfile.LineEndingByID(n.lineEnding).Short }).Style(muted)
		ui.Text(func() string { n.ver.Get(); return textfile.EncodingByID(n.encoding).Label }).Style(muted)
		ui.Text(func() string {
			n.ver.Get()
			switch {
			case n.path == "":
				return "Not saved"
			case n.missing:
				return "Deleted"
			case n.edited:
				return "Edited"
			}
			return "Saved"
		}).Style(muted)
		// The zoom, while it is not 100%: clicking it restores it.
		ui.Show(func() bool { return n.ws != nil && n.ws.zoomed() }, func() {
			ui.ButtonBase().Label("Restore default zoom").Tooltip(n.ws.keyTip("Restore default zoom", "view.resetZoom")).
				Children(func() {
					ui.Text(func() string {
						n.ws.trackedAppearance()
						return fmt.Sprintf("%d%%", n.ws.zoomPercent())
					}).Style(muted)
				}).
				OnClick(func() { n.ws.resetZoom() })
		})
	})
}
