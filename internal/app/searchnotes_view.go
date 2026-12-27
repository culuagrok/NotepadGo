package app

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad/internal/textfile"
)

const searchNotesLabel = "Search All Notes…"

// notesSearch is the state of a window's Search All Notes: what was typed
// stays for the next time it opens.
type notesSearch struct {
	open, regex, matchCase, word, files *ui.Signal[bool]
	query                               *ui.Signal[string]
}

// notesSearch returns the search of w, made the first time.
func (w *workspace) notesSearch() *notesSearch {
	if w.search == nil {
		w.search = &notesSearch{open: ui.NewSignal(false), regex: ui.NewSignal(false), matchCase: ui.NewSignal(false),
			word: ui.NewSignal(false), files: ui.NewSignal(true), query: ui.NewSignal("")}
	}
	return w.search
}

// searchNotes opens Search All Notes, for the text selected when it is
// within a line.
func (w *workspace) searchNotes() {
	st := w.notesSearch()
	if st.open.Peek() {
		return
	}
	if n := w.active(); n != nil {
		if sel := n.code.Selection(); !sel.Empty() && sel.End()-sel.Start() <= 200 {
			if text := n.code.Buffer.Slice(sel.Start(), sel.End()); strings.TrimSpace(text) != "" && !strings.Contains(text, "\n") {
				if st.regex.Peek() {
					text = regexp.QuoteMeta(text)
				}
				st.query.Set(text)
			}
		}
	}
	st.open.Set(true)
	w.invalidate()
}

// searchDialog mounts Search All Notes.
func (w *workspace) searchDialog() {
	st := w.notesSearch()
	ui.Dialog(st.open, func(panel ui.Element) { w.searchPanel(st, panel) })
}

// searchPanel makes the content of the open search: the field and its
// options, what was found by document, and how much.
func (w *workspace) searchPanel(st *notesSearch, panel ui.Element) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	small := s.FontSize(t.FontSize - 1)
	tabs := w.searchTabs()
	// The list of files is made once for a folder, by the first search that
	// needs it, and again when the window's folder changes.
	native := w.win != nil
	// Only another folder starts the search over, not a read of its tree.
	folder := ui.NewMemo(func() string {
		dir, _ := w.searchRoot()
		return dir
	})
	var (
		root  string
		life  context.Context
		files func() []searchDoc
	)
	end := func() {}
	look := func(dir string) {
		if files != nil && dir == root {
			return
		}
		end()
		root = dir
		ctx, cancel := context.WithCancel(context.Background())
		life, end = ctx, cancel
		files = sync.OnceValue(func() []searchDoc {
			var recent []string
			if native {
				recent = mygo.App.RecentDocuments()
			}
			return nearbyDocs(ctx, dir, tabs, recent)
		})
	}

	result := ui.NewSignalFunc(searchResult{}, nil).OwnedWrite()
	rows := func() []searchRow { return result.Get().rows }
	chosen := ui.NewSignal("").OwnedWrite()
	busy := ui.NewSignal(false).OwnedWrite()
	problem := ui.NewSignal("").OwnedWrite()

	var list *ui.ListElement[searchRow, string]
	at := func() int {
		id := chosen.Peek()
		return slices.IndexFunc(result.Peek().rows, func(r searchRow) bool { return r.id == id })
	}
	// step moves the choice by n matches, past headings.
	step := func(n int) {
		all := result.Peek().rows
		i, d := at(), 1
		if n < 0 {
			n, d = -n, -1
		}
		for j := i + d; n > 0 && j >= 0 && j < len(all); j += d {
			if !all[j].header {
				i = j
				n--
			}
		}
		if i >= 0 {
			chosen.Set(all[i].id)
			// The first match of a document shows with its heading.
			if d < 0 && i > 0 && all[i-1].header {
				list.ScrollTo(i-1, 0)
			}
			list.ScrollTo(i, 0)
		}
	}
	open := func(r searchRow) {
		st.open.Set(false)
		w.openMatch(r, searchQuery{text: st.query.Peek(), regex: st.regex.Peek(), matchCase: st.matchCase.Peek(), word: st.word.Peek()})
	}

	stop := func() {}
	ui.OnCleanup(func() { stop(); end() })
	fresh := true       // no match of the query typed shows yet
	enter := false      // Enter was pressed before one did
	var turn sync.Mutex // one search runs at a time
	ui.Effect(func() {
		q := searchQuery{st.query.Get(), st.regex.Get(), st.matchCase.Get(), st.word.Get(), st.files.Get()}
		dir := folder.Get()
		ui.Untrack(func() struct{} {
			stop()
			look(dir)
			fresh, enter = true, false
			problem.Set("")
			var re *regexp.Regexp
			if strings.TrimSpace(q.text) != "" {
				var err error
				if re, err = q.compile(); err != nil {
					problem.Set("Invalid regex: " + regexError(err))
				}
			}
			if re == nil {
				busy.Set(false)
				result.Set(searchResult{})
				chosen.Set("")
				return struct{}{}
			}
			busy.Set(true)
			ctx, cancel := context.WithCancel(life)
			stop = cancel
			show := func(r searchResult, done bool) {
				c.Post(func() {
					if ctx.Err() != nil {
						return
					}
					result.Set(r)
					busy.Set(!done)
					if fresh && len(r.rows) > 1 {
						fresh = false
						if enter {
							open(r.rows[1])
							return
						}
						chosen.Set(r.rows[1].id)
						list.ScrollTo(0, 0)
					}
				})
			}
			list := files
			go func() {
				turn.Lock()
				defer turn.Unlock()
				runSearch(ctx, q, re, tabs, list, show)
			}()
			return struct{}{}
		})
	})

	toggle := func(on *ui.Signal[bool], label string, tip func() string) {
		ui.ToggleBase(on).Label(tip).Tooltip(tip).KeepFocus().
			Style(s.MinWidth(t.Space(7)), s.Height(t.Space(7)), s.Padding(0, t.Space(1.5)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Radius(t.Radius-2), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Checked(s.Background(s.Palette.Accent.Alpha(0.22)), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent))).
			Children(func() { ui.Text(label).Style(small, s.SingleLine(true)) })
	}
	flip := func(sig *ui.Signal[bool]) func() { return func() { sig.Set(!sig.Peek()) } }

	panel.Label("Search All Notes").Style(s.Width(720), s.MaxWidth(s.Percent(100)), s.MaxHeight(s.Percent(100)), s.Padding(t.Space(2.5)), s.Gap(t.Space(2)), s.Radius(12)).
		OnShortcut(ui.Alt, ui.KeyR, flip(st.regex)).
		OnShortcut(ui.Alt, ui.KeyC, flip(st.matchCase)).
		OnShortcut(ui.Alt, ui.KeyW, flip(st.word)).
		OnShortcut(ui.Alt, ui.KeyF, flip(st.files))
	field := ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Align(s.Center), s.NoShrink(true))
	field.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyDown:
			step(1)
		case ui.KeyUp:
			step(-1)
		case ui.KeyPageDown:
			step(10)
		case ui.KeyPageUp:
			step(-10)
		default:
			return false
		}
		return true
	})
	var in *ui.TextInputElement
	field.Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MarginRight(t.Space(1))).Children(func() {
			in = ui.TextInput(st.query).Placeholder(func() string { return w.searchHint().notes }).SetTextSelection(0, math.MaxInt).
				OnSubmit(func() {
					// Until the search answers, the rows are of what was typed before.
					if fresh {
						enter = true
					} else if i := at(); i >= 0 {
						open(result.Peek().rows[i])
					}
				})
			in.Label("Search All Notes").Style(s.Width(s.Fill)).Focus()
		})
		is := func(tip string) func() string { return func() string { return tip } }
		toggle(st.regex, ".*", is("Regular expression (Alt+R)"))
		toggle(st.matchCase, "Aa", is("Match case (Alt+C)"))
		toggle(st.word, "\"\"", is("Whole word (Alt+W)"))
		toggle(st.files, "Files", func() string { return w.searchHint().files })
	})

	list = ui.List(rows, func(r searchRow) string { return r.id }, func(r searchRow, row ui.ListRow) {
		if r.header {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(t.Space(2)), s.Padding(0, t.Space(2)), s.Background(s.Palette.Surface)).Children(func() {
				ui.Text(r.doc.title).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(s.Percent(50)), s.NoShrink(true))
				ui.Text(r.doc.detail).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(t.FontSize-2), s.TextColor(s.Palette.TextMuted))
				count := fmt.Sprint(r.count)
				if r.more {
					count += "+"
				}
				ui.Text(count).Style(s.NoShrink(true), s.FontSize(t.FontSize-2), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		row.Element().OnClick(func() { open(r) })
		ui.Effect(func() {
			if row.Selected() {
				in.ActiveDescendant(row.Element())
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(t.Space(3)), s.Padding(0, t.Space(2))).Children(func() {
			ui.Text(fmt.Sprint(r.line+1)).Style(s.Width(t.Space(11)), s.NoShrink(true), s.TextAlign(s.End), s.FontFeatures("tnum"), s.FontSize(t.FontSize-2),
				s.TextColor(func() s.Color {
					if row.Selected() {
						return s.Palette.AccentText
					}
					return s.Palette.TextMuted
				}))
			ui.Spans(func() []ui.Span {
				mark := s.Palette.Accent.Alpha(0.24)
				if row.Selected() {
					mark = s.Palette.AccentText.Alpha(0.28)
				}
				return []ui.Span{{Text: r.snippet[:r.from]},
					{Text: r.snippet[r.from:r.to], Style: s.Of(s.FontWeight(s.Semibold), s.Background(mark), s.Radius(2))},
					{Text: r.snippet[r.to:]}}
			}).Style(small, s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		})
	}).Select(chosen).
		Header(func(r searchRow) bool { return r.header }).
		RowLabel(func(r searchRow) string {
			if r.header {
				return r.doc.title
			}
			return fmt.Sprintf("Line %d: %s", r.line+1, r.snippet)
		}).
		RowStyle(s.Of(s.Padding(0), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)))).
		RowHeight(max(28, t.FontSize*1.5+8))
	list.KeepFocus()
	list.Label("Matches").Style(s.Height(400), s.MinHeight(0), s.Padding(0))
	in.Controls(list.Element)

	ui.Text(func() string {
		if p := problem.Get(); p != "" {
			return p
		}
		if strings.TrimSpace(st.query.Get()) == "" {
			return "Unsaved notes, sticky notes and other windows are searched too"
		}
		return result.Get().summary(busy.Get())
	}).Role(ui.RoleStatus).Style(s.NoShrink(true), s.Padding(0, t.Space(1)), s.FontSize(t.FontSize-2), s.SingleLine(true), s.Ellipsis("…"),
		s.TextColor(func() s.Color {
			if problem.Get() != "" {
				return s.Palette.Danger
			}
			return s.Palette.TextMuted
		}))
}

// summary tells how much was found.
func (r searchResult) summary(busy bool) string {
	count := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	text := count(r.hits, "match", "matches") + " in " + count(r.docs, "document", "documents")
	switch {
	case r.hits == 0 && busy:
		return "Searching…"
	case r.hits == 0:
		text = "No matches"
	case busy:
		return text + " · searching files…"
	}
	if r.limited {
		text += " · there may be more, type more to narrow it down"
	}
	if r.skipped > 0 {
		text += " · " + count(r.skipped, "large or online-only file", "large or online-only files") + " skipped"
	}
	return text
}

// openMatch shows the match r of q selected in its document, in whichever
// window has it, or opens its file.
func (w *workspace) openMatch(r searchRow, q searchQuery) {
	g := w.group()
	if r.doc.tab != "" {
		for _, o := range g.windows {
			for _, n := range o.notes {
				if n.id != r.doc.tab {
					continue
				}
				o.choose(n)
				if o != w && o.win != nil {
					o.win.Show()
					o.win.Focus()
				}
				n.showMatch(r, q)
				return
			}
		}
		return
	}
	// A sticky note shows one document: the file opens among the tabs.
	t := w
	if w.sticky {
		if t = g.desk(); t == nil {
			t = g.newDesk()
		}
	}
	load := func() {
		t.later(t.readForOpen(g, r.doc.path, func(path string, f textfile.File, st textfile.Stamp, err error) {
			t.openRead(path, f, st, err)
			if err == nil {
				if o, n := g.find(r.doc.path); n != nil {
					n.showMatch(r, q)
					if o == t && t != w && t.win != nil {
						t.win.Show()
						t.win.Focus()
					}
				}
			}
		}))
	}
	if t.win == nil {
		load()
	} else {
		go load()
	}
}

// showMatch selects the match r in n and scrolls to it, or goes to its
// line when the text changed since. Find Next goes on from there.
func (n *note) showMatch(r searchRow, q searchQuery) {
	b := n.code.Buffer
	n.code.SetFindQuery(editor.FindQuery{Text: q.text, CaseSensitive: q.matchCase, WholeWord: q.word, Regexp: q.regex})
	if r.end > b.Len() || b.Slice(r.start, r.end) != r.match {
		n.code.GoTo(editor.Pos{Line: min(r.line, b.LineCount()-1)})
	} else {
		n.code.GoTo(b.Pos(r.start))
		n.code.Select(r.start, r.end)
	}
	n.code.Refresh()
	n.ws.invalidate()
}
