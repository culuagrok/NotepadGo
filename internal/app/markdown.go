package app

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// isMarkdown reports whether a file's name says it holds Markdown.
func isMarkdown(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return true
	}
	return false
}

func (n *note) canInsertMarkdownBlock() bool {
	return n != nil && !n.paper && (n.path == "" || isMarkdown(n.path))
}

// Insert a standalone preview block in one undoable edit, leaving the
// caret after it so that it renders immediately.
func (n *note) insertMarkdownBlock(block string) {
	if !n.canInsertMarkdownBlock() {
		return
	}
	text := n.code.Buffer.String()
	s := n.code.Selection()
	lo, hi := s.Start(), s.End()
	before, after := text[:lo], text[hi:]

	// Prepend a blank line at offset 0 so the block starts on line 1; on
	// session restore the caret resets to line 0, which would otherwise
	// sit on the block and hide the preview.
	prefix := "\n\n"
	switch {
	case before == "\n", strings.HasSuffix(before, "\n\n"):
		prefix = ""
	case before == "", strings.HasSuffix(before, "\n"):
		prefix = "\n"
	}

	suffix := "\n\n"
	switch {
	case strings.HasPrefix(after, "\n\n"):
		suffix = ""
	case strings.HasPrefix(after, "\n"):
		suffix = "\n"
	}

	caret := lo + len(prefix) + len(block) + 2
	n.apply([]editor.Edit{{Start: lo, End: hi, Text: prefix + block + suffix}}, []editor.Selection{{Anchor: caret, Head: caret}})
	if !n.preview {
		n.togglePreview()
		n.syncPath()
	}
}

// languageFor returns the language that highlights a file, by its name,
// or nil for plain text: an unsaved document, a .txt or a .log.
func languageFor(path string) *editor.Language {
	if path == "" {
		return nil
	}
	if isMarkdown(path) {
		return editor.LanguageFor("x.md")
	}
	if l := scriptLanguage(path); l != nil {
		return l
	}
	return editor.LanguageFor(path)
}

// newEditor returns the state of the code editor that edits text.
func newEditor(text string) *editor.State {
	return &editor.State{Buffer: editor.NewBuffer(text), Bindings: selectionBindings}
}

// setText replaces the editor's text, without undo history, as when the
// file is read again.
func (n *note) setText(text string) {
	n.code.Buffer.Reset(text)
	n.seen = n.code.Buffer.Version()
	n.cachedText = text
	n.textVer = n.seen
	n.savedInBuf = text == n.saved.Text
	n.rev++
}

// language is what highlights n's text: its file's, or Markdown for an
// untitled document in the live preview.
func (n *note) language() *editor.Language {
	if n.path == "" && n.preview {
		return editor.LanguageFor("x.md")
	}
	return languageFor(n.path)
}

// syncPath follows the document's path: its highlighting, and the folder
// the live preview loads pictures from.
func (n *note) syncPath() {
	path := n.path
	if path == n.shown && n.code.Buffer.Language() == n.language() {
		return
	}
	n.shown = path
	n.code.Buffer.SetLanguage(n.language())
	n.md.LoadImage = nil
	if path != "" {
		n.md.LoadImage = markdown.FileImages(filepath.Dir(path))
	}
}

// syncText follows edits in the editor without flattening the buffer on
// every keystroke, and reports whether the buffer version changed.
func (n *note) syncText() bool {
	v := n.code.Buffer.Version()
	if v == n.seen {
		return false
	}
	n.seen = v
	n.rev++
	wasEdited := n.edited
	n.updateEdited()
	n.ws.touch()
	if n.edited != wasEdited {
		n.touchView() // the tab, the title and the status bar show the change
	} else if n.charVer != nil {
		n.charVer.Update(inc)
	}
	return true
}

// editorLook is what the editor of a note shows as the window and the
// zoom have it.
type editorLook struct {
	options uint64
	paper   paperStyle // zero outside paper mode
	family  string
	size    float32
	wrap    bool
	path    string
	theme   string // the look of View > Theme
	// sticky tells that it shows in a sticky note: without line numbers,
	// its lines wrapped.
	sticky bool
	// live tells the Markdown live preview, which shows as a sticky note
	// does.
	live        bool
	transparent bool
	stripes     stripeColors // View > Alternate Line Colors; none in paper mode
}

// look is the editor's look for n now.
func (n *note) look() editorLook {
	var family string
	if n.ws != nil {
		family = n.ws.appearance().FontFamily
	}
	look := editorLook{
		family: family, size: n.ws.textSize(), wrap: n.ws.wraps(n), path: n.path,
		theme: ui.Untrack(n.ws.codeLook), sticky: n.ws != nil && n.ws.sticky, live: n.liveOn(),
	}
	if n.ws != nil && n.ws.group().prefs != nil {
		look.options = n.ws.group().prefs.version.Peek()
	}
	if n.paper && n.ws != nil {
		look.paper = n.ws.appearance().Paper
		look.size = max(8, look.size*float32(look.paper.Size)/defaultTextSize)
		if look.paper.Font != "" {
			look.family = look.paper.Font
		}
	} else {
		look.transparent = n.background().Path != ""
		if n.ws != nil {
			look.stripes = n.ws.group().stripeColors()
		}
	}
	return look
}

// applyLook gives n's editor its look: the zoom's size, word wrap and the
// highlighting of its file, in the colors of the look.
func (n *note) applyLook(l editorLook) {
	n.code.Font.Size = l.size
	n.code.Font.Family = l.family
	n.code.SoftWrap = l.wrap || l.sticky || l.live
	n.code.LineNumbers = editor.LineNumbersOn
	n.code.NoActiveLine = false
	n.code.NoIndentGuides = false
	n.code.NoFolding = false
	if n.ws != nil && n.ws.group().prefs != nil {
		n.ws.group().prefs.current.editorOptions(n.code)
	}
	if l.sticky || l.live {
		n.code.LineNumbers = editor.LineNumbersOff
	}
	n.code.Theme = codeThemes[l.theme]
	if l.transparent {
		var theme editor.Theme
		if n.code.Theme != nil {
			theme = *n.code.Theme
		}
		theme.Background = s.Transparent
		n.code.Theme = &theme
	}
	n.code.LineHeight = 0
	if l.paper.Size > 0 {
		n.code.LineHeight = l.paper.lineHeight()
		n.code.Theme = l.paper.theme()
		n.code.LineNumbers = editor.LineNumbersOff
		n.code.NoActiveLine = true
		n.code.NoIndentGuides = true
		n.code.NoFolding = true
		n.code.SoftWrap = true
	}
	n.setStripeColors(l.stripes)
	n.syncPath()
}

// editorPane makes the editor, which fills the room it is given, and
// follows the edits, the zoom and word wrap.
func (n *note) editorPane() {
	n.applyLook(n.look())
	if n.ws != nil {
		if p := n.ws.group().prefs; p != nil {
			ui.Watch(p.keyVersion.Get, func(uint64, uint64) { n.code.Bindings = p.keys.editorBindings; n.code.Refresh() })
		}
	}
	var ed ui.Element
	n.paperSheet(func() {
		ed = editor.View(n.code).Key("editor").Style(s.Grow(1), s.Width(s.Fill)).AutoFocus()
		n.width = ed.Size()
		if n.ws != nil {
			ui.Watch(n.ws.editorFocus.Get, func(v, was uint64) {
				if v != was {
					ed.Focus(ui.FocusOptions{PreventScroll: true})
				}
			})
			ui.Watch(ed.Focused, func(on, _ bool) {
				if !on {
					n.ws.chordState = pendingKeys{}
				}
			})
		}
		ui.Watch(func() bool { n.ver.Get(); return n.settingsOpen }, func(open, wasOpen bool) {
			if wasOpen && !open && !n.movingBackground {
				ed.Focus(ui.FocusOptions{PreventScroll: true})
			}
		})
		ui.Watch(func() bool { n.ver.Get(); return n.movingBackground }, func(moving, wasMoving bool) {
			if wasMoving && !moving {
				ed.Focus(ui.FocusOptions{PreventScroll: true})
			}
		})
	})
	n.mountSubscriptionDialog()
	n.mountAccountDialog()
	n.mountTaskDialog()
	n.mountKanbanDialog(func() ui.Rect { return ed.Bounds() })
	n.livePreview()
	n.followStripes()
	ui.Watch(n.code.Version, func(uint64, uint64) { n.syncText() })
	ui.Watch(func() editorLook {
		n.ver.Get()
		if n.ws != nil {
			n.ws.group().ver.Get()
			n.ws.ver.Get() // a sticky note, or a window again
		}
		n.ws.codeLook()
		return n.look()
	}, func(l, prev editorLook) {
		if l != prev {
			n.applyLook(l)
			n.code.Refresh()
		}
	})
}

// body makes the editor, which shows the Markdown live preview when it
// is on (livepreview.go), once no other window shows it. The editor's
// state keeps the window it was last made in, and lets it go as the
// editor there goes: made in a second window first, as the first one
// closes after, it would be left bound to no window, and the next change
// of focus would crash the app. So a window shows n's editor only once
// the one that showed it let it go.
func (n *note) body() {
	here := new(byte)
	ui.DynamicOn(func() bool {
		n.freed.Get()
		return n.holder == nil || n.holder == here
	}, func(mine bool) {
		if !mine {
			return
		}
		n.holder = here
		// Registered before the editor is made, it runs after the
		// editor's own cleanup: the window waiting for the editor makes
		// it once this one let it go.
		ui.OnCleanup(func() {
			if n.holder == here {
				n.holder = nil
				n.freed.Update(inc)
			}
		})
		n.editorPane()
	})
}
