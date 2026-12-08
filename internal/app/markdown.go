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

// languageFor returns the language that highlights a file, by its name,
// or nil for plain text: an unsaved document, a .txt or a .log.
func languageFor(path string) *editor.Language {
	if path == "" {
		return nil
	}
	if isMarkdown(path) {
		return editor.LanguageFor("x.md")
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
	n.text = text
	n.code.Buffer.Reset(text)
	n.seen = n.code.Buffer.Version()
	n.rev++
}

// syncPath follows the document's path: its highlighting, and the folder
// the preview loads images from.
func (n *note) syncPath() {
	path := n.path
	if path == n.shown && n.code.Buffer.Language() == languageFor(path) {
		return
	}
	n.shown = path
	n.code.Buffer.SetLanguage(languageFor(path))
	n.md.LoadImage = nil
	if path != "" {
		n.md.LoadImage = markdown.FileImages(filepath.Dir(path))
	}
}

// syncText takes the editor's text into the document once it changes,
// and reports whether it did.
func (n *note) syncText() bool {
	v := n.code.Buffer.Version()
	if v == n.seen {
		return false
	}
	n.seen = v
	n.text = n.code.Buffer.String()
	n.rev++
	n.updateEdited()
	n.ws.touch()
	n.touchView() // the tab, the title and the status bar show the change
	return true
}

// editorLook is what the editor of a note shows as the window and the
// zoom have it.
type editorLook struct {
	size  float32
	wrap  bool
	path  string
	theme string // the look of View > Theme
	// sticky tells that it shows in a sticky note: without line numbers,
	// its lines wrapped.
	sticky bool
}

// look is the editor's look for n now.
func (n *note) look() editorLook {
	return editorLook{n.ws.textSize(), n.ws.wraps(n), n.path, ui.Untrack(n.ws.codeLook), n.ws != nil && n.ws.sticky}
}

// applyLook gives n's editor its look: the zoom's size, word wrap and the
// highlighting of its file, in the colors of the look.
func (n *note) applyLook(l editorLook) {
	n.code.Font.Size = l.size
	n.code.SoftWrap = l.wrap || l.sticky
	n.code.LineNumbers = editor.LineNumbersOn
	if l.sticky {
		n.code.LineNumbers = editor.LineNumbersOff
	}
	n.code.Theme = codeThemes[l.theme]
	n.syncPath()
}

// editorPane makes the editor, which fills the room it is given, and
// follows the edits, the zoom and word wrap.
func (n *note) editorPane() {
	if n.code.OnInput == nil {
		n.code.OnInput = n.editorInput
	}
	n.applyLook(n.look())
	editor.View(n.code).Key("editor").Style(s.Grow(1), s.Width(s.Fill)).AutoFocus()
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

// previewLook is what the Markdown preview of a note is made with: the
// size of its text and the file whose folder it loads images from.
type previewLook struct {
	size  float32
	path  string
	theme string // the look of View > Theme
}

// previewPane makes the Markdown preview of the text, made anew when the
// zoom or the file changes.
func (n *note) previewPane() {
	c := ui.Current()
	ui.DynamicOn(func() previewLook {
		n.ver.Get()
		if n.ws != nil {
			n.ws.group().ver.Get()
		}
		if n.ws != nil {
			n.ws.ver.Get() // a note's color
		}
		return previewLook{n.ws.previewTextSize(c.Theme().FontSize), n.path, n.ws.codeLook()}
	}, func(l previewLook) {
		n.syncPath()
		n.md.Theme = nil
		if code := previewCode[l.theme]; l.size != 0 || code != nil {
			n.md.Theme = &markdown.Theme{FontSize: l.size, CodeColors: code}
		}
		ui.ScrollView().Key("preview").Style(s.Grow(1), s.Width(s.Fill), s.Padding(16, 24)).Children(func() {
			markdown.View(func() string { n.ver.Get(); return n.text }, &n.md)
		})
	})
}

// body makes the editor, beside the preview when it shows.
func (n *note) body() {
	ui.DynamicOn(func() bool { n.ver.Get(); return n.preview }, func(preview bool) {
		if !preview {
			n.editorPane()
			return
		}
		ui.SplitPercent(n.split,
			func() { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(n.editorPane) },
			func() { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(n.previewPane) },
		).Reset(50).Key("split").Style(s.Grow(1), s.Width(s.Fill))
	})
}
