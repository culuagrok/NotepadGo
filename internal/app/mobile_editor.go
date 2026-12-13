package app

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *mobileApp) document(d *mobileNote) {
	n, c := d.editor, ui.Current()
	more := a.noteSheet(d)
	var title ui.Element
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(4, 6)).Children(func() {
		mobileButton("back", "Back to Notes", func() { a.open(nil) })
		title = ui.Column().Focusable().FocusRing(false).Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { n.ver.Get(); return d.title() }).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
			ui.Text(func() string {
				n.ver.Get()
				if a.draft == d {
					return "New note"
				}
				return a.saved.Get()
			}).Role(ui.RoleStatus).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.MaxLines(1))
		})
		mobileButton("more", "More", more)
	})
	mobileDivider()
	var ed ui.Element
	ui.Watch(func() float32 { return max(1, c.Preferences().TextScale) }, func(scale, _ float32) {
		a.ws.appearance().FontSize = 17 * scale
		a.ws.group().ver.Update(inc)
	})
	apply := func() {
		look := n.look()
		look.sticky = true // soft wrap, no gutter
		if languageFor(d.Name) == nil || n.liveOn() {
			look.family = "system-ui"
		}
		if n.paper {
			look.family = look.paper.Font
			look.size = n.ws.textSize() * float32(look.paper.Size) / 17
		}
		n.applyLook(look)
		n.code.NoActiveLine = true
		n.code.NoIndentGuides = true
		n.code.NoFolding = true
		if !n.paper && !n.preview {
			n.code.Buffer.SetLanguage(languageFor(d.Name))
		}
		n.code.Refresh()
	}
	apply()
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Dynamic(func() s.Attr {
		n.ver.Get()
		if n.paper {
			return s.Padding(0)
		}
		return s.Padding(12, 8)
	})).Children(func() {
		n.paperSheet(func() {
			prevInput := n.code.OnInput
			n.code.OnInput = func(ev editor.InputEvent) bool {
				if prevInput != nil && prevInput(ev) {
					return true
				}
				return a.mobileEditorInput(d, ev)
			}
			ed = editor.View(n.code).Key("editor").Label("Note text").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
			n.width = ed.Size()
			if a.focusNew {
				ed.AutoFocus()
				a.focusNew = false
			}
		})
	})
	a.mobileLive(d, ed)
	ui.Watch(n.code.Version, func(uint64, uint64) { a.edited(d) })
	type display struct {
		paper, preview bool
		name           string
		size           float32
	}
	ui.Watch(func() display {
		n.ver.Get()
		a.ws.group().ver.Get()
		return display{d.Paper, d.Preview, d.Name, n.ws.textSize()}
	}, func(display, display) { apply() })
	done := func() { title.Focus(ui.FocusOptions{PreventScroll: true}); a.checkpoint() }
	wasEditing := true
	run := func(cmd editor.Command) {
		n.code.Run(cmd)
		n.code.Refresh()
	}
	find := func() {
		wasEditing = ed.Focused()
		n.findCommand(editor.Find, func(f *editor.FindBar) { f.Replacing().Set(false) })
	}
	closeFind := func() {
		if f := n.find.bar.Peek(); f != nil {
			f.Close()
			if !wasEditing {
				c.Post(func() {
					if a.active.Peek() == d {
						done()
					}
				})
			}
		}
	}
	back := func() {
		if n.find.bar.Peek() != nil {
			closeFind()
		} else if ed.Focused() {
			done()
		} else {
			a.open(nil)
		}
	}
	ui.Shortcut(0, ui.KeyBack, back)
	ui.Shortcut(0, ui.KeyEscape, back)
	ui.DynamicOn(n.find.bar.Get, func(f *editor.FindBar) {
		if f != nil {
			mobileFind(f, closeFind)
			return
		}
		ui.DynamicOn(ed.Focused, func(editing bool) {
			if editing {
				a.mobileFormatBar(d)
			}
			mobileBar(func() {
				if editing {
					mobileButton("undo", "Undo", func() { run(editor.Undo) }).KeepFocus().Disabled(func() bool { n.code.Version(); return !n.code.Buffer.CanUndo() })
					mobileButton("redo", "Redo", func() { run(editor.Redo) }).KeepFocus().Disabled(func() bool { n.code.Version(); return !n.code.Buffer.CanRedo() })
					mobileButton("search", "Find", find).KeepFocus()
					mobileAction("", "Done", done).KeepFocus()
				} else {
					mobileAction("search", "Find", find).KeepFocus()
					mobileAction("paper", "Paper", func() {
						d.Paper = !d.Paper
						n.setPaper(d.Paper, false)
						a.keep(d)
						a.checkpoint()
					}).Style(s.Background(func() s.Color {
						n.ver.Get()
						if d.Paper {
							return s.Palette.Accent.Alpha(.15)
						}
						return s.Transparent
					}))
					a.newButton()
				}
			})
		})
	})
}

func mobileFind(f *editor.FindBar, closeFind func()) {
	count := func() int { f.Status().Get(); k, _ := f.Matches(); return k }
	disabled := func() bool { return count() == 0 }
	mobileDivider()
	ui.Row().Style(s.Width(s.Fill), s.Padding(2, 6), s.Align(s.Center)).Children(func() {
		f.QueryInput(ui.TextInput(f.Query()).Placeholder("Find").SetTextSelection(0, math.MaxInt)).Label("Find in note").AutoFocus().
			Style(s.Grow(1), s.MinWidth(0), s.MinHeight(48), s.Radius(12))
		mobileButton("up", "Previous match", f.Previous).KeepFocus().Disabled(disabled)
		mobileButton("down", "Next match", f.Next).KeepFocus().Disabled(disabled)
		mobileButton("close", "Close Find", closeFind).KeepFocus()
	})
	ui.Row().Style(s.Width(s.Fill), s.Padding(0, 12), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			f.Status().Get()
			if f.Query().Get() == "" {
				return ""
			}
			total, i := f.Matches()
			if total == 0 {
				return "No matches"
			}
			return fmt.Sprintf("%d / %d", i+1, total)
		}).Role(ui.RoleStatus).Style(s.Grow(1), s.TextColor(s.Palette.TextMuted))
		mobileAction("", "Replace…", func() { f.Replacing().Set(!f.Replacing().Peek()) }).KeepFocus()
	})
	ui.Show(f.Replacing(), func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(4, 6), s.Align(s.Center)).Children(func() {
			f.ReplacementInput(ui.TextInput(f.Replacement()).Placeholder("Replace with")).Label("Replacement").
				Style(s.Grow(1), s.MinWidth(0), s.MinHeight(48))
			mobileAction("", "Replace", f.Replace).KeepFocus().Disabled(disabled)
			mobileAction("", "All", f.ReplaceAll).Label("Replace all").KeepFocus().Disabled(disabled)
		})
	})
}
