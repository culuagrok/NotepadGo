package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/mobile"
)

func mobileSheet(open *ui.Signal[bool], label string, body func()) {
	mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{.85, 1}, Label: label}, func() {
		ui.Row().Style(s.Padding(0, 12, 0, 18), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Text(label).Style(s.FontWeight(s.Bold), s.Grow(1), s.FontSize(19))
			mobileButton("close", "Close sheet", func() { open.Set(false) })
		})
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Padding(4, 16, 16, 16), s.Gap(6)).Children(body)
	})
}

func sheetAction(label string, action func()) ui.Element {
	return mobileAction("", label, action).Style(s.Width(s.Fill), s.Justify(s.Start), s.Background(s.Palette.Surface))
}

func (a *mobileApp) noteSheet(d *mobileNote) func() {
	c := ui.Current()
	open := ui.NewSignal(false)
	page := ui.NewSignal("")
	closeSheet := func() { open.Set(false) }
	mobileSheet(open, "Note actions", func() {
		ui.DynamicOn(page.Get, func(screen string) {
			switch screen {
			case "original":
				ui.Text("Replace the contents of “" + d.original.name + "” with this note? Autosave only updates the local copy.")
				sheetAction("Cancel", closeSheet)
				sheetAction("Save changes to file", func() { closeSheet(); a.saveOriginal(d) }).Disabled(a.picker)
			case "rename":
				name := ui.NewSignal(d.Name)
				rename := func() {
					d.Name = strings.TrimSpace(mobileExcerpt(name.Peek()))
					d.editor.name = d.Name
					d.editor.touchView()
					a.keep(d)
					a.checkpoint()
					closeSheet()
				}
				ui.TextInput(name).Placeholder("Use first line").OnSubmit(rename).Label("Note name").AutoFocus().Style(s.Width(s.Fill), s.MinHeight(48))
				sheetAction("Save name", rename)
			case "headings":
				hs := headings(parser.New(parser.Default), d.Text)
				if len(hs) == 0 {
					ui.Text("No Markdown headings")
				}
				for _, h := range hs {
					sheetAction(h.title, func() { d.editor.jumpTo(h); closeSheet() }).Style(s.Padding(8, 12+float32(h.level-1)*10))
				}
			default:
				ui.Text(d.details()).Style(s.TextColor(s.Palette.TextMuted), s.Padding(6, 8))
				sheetAction("Rename", func() { page.Set("rename") })
				pin := "Pin note"
				if d.Pinned {
					pin = "Unpin note"
				}
				sheetAction(pin, func() {
					d.Pinned = !d.Pinned
					a.keep(d)
					a.checkpoint()
					closeSheet()
				})
				sheetAction("Share text", func() { closeSheet(); a.shareText(d) }).Disabled(a.picker)
				if d.original != nil {
					sheetAction("Save to original", func() { page.Set("original") }).Disabled(a.picker)
				}
				sheetAction("Export a copy", func() { closeSheet(); a.export(d) }).Disabled(a.picker)
				if !d.Paper {
					preview := "Show Markdown preview"
					if d.Preview {
						preview = "Hide Markdown preview"
					}
					sheetAction(preview, func() {
						d.Preview = !d.Preview
						d.editor.togglePreview()
						a.keep(d)
						a.checkpoint()
						closeSheet()
					})
					sheetAction("Headings", func() { page.Set("headings") })
				}
				sheetAction("Move to Trash", func() {
					closeSheet()
					if d == a.draft {
						a.open(nil)
						return
					}
					a.trash(d, true)
					c.ToastAction("Moved to Trash", "Undo", func() { a.trash(d, false) })
				}).Style(s.TextColor(s.Palette.Danger))
			}
		})
	})
	return func() { page.Set(""); open.Set(true) }
}

func (a *mobileApp) trashSheet() func() {
	open := ui.NewSignal(false)
	confirm := ui.NewSignal[*mobileNote](nil)
	mobileSheet(open, "Trash", func() {
		ui.DynamicOn(confirm.Get, func(chosen *mobileNote) {
			if chosen != nil {
				ui.Text("Permanently delete “" + chosen.title() + "”? This can’t be undone.")
				sheetAction("Cancel", func() { confirm.Set(nil) })
				sheetAction("Delete permanently", func() { a.remove(chosen); confirm.Set(nil) }).Style(s.TextColor(s.Palette.Danger))
				return
			}
			ui.DynamicOn(a.list.Get, func(uint64) {
				empty := true
				for _, d := range a.notes {
					if !d.Trash {
						continue
					}
					empty = false
					ui.Text(d.title()).Style(s.FontWeight(s.Semibold), s.MaxLines(2))
					ui.Row().Children(func() {
						mobileAction("", "Restore", func() { a.trash(d, false) })
						mobileAction("", "Delete…", func() { confirm.Set(d) }).Style(s.TextColor(s.Palette.Danger))
					})
					mobileDivider()
				}
				if empty {
					ui.Text("Trash is empty")
				}
			})
		})
	})
	return func() { confirm.Set(nil); open.Set(true) }
}
