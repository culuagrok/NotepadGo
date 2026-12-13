package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"notepad/internal/textfile"
)

func (a *mobileApp) importFile() {
	if a.picker.Peek() {
		return
	}
	a.picker.Set(true)
	post, win := a.post, a.ws.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "Import a text file"})
		var f textfile.File
		if err == nil && len(paths) > 0 {
			f, _, err = textfile.Load(paths[0], "")
		}
		post(func() {
			a.picker.Set(false)
			if err != nil {
				a.toast("Import failed: " + err.Error())
				return
			}
			if len(paths) == 0 {
				return
			}
			a.importCopy(filepath.Base(paths[0]), f)
		})
	}()
}

func (a *mobileApp) importCopy(name string, f textfile.File) {
	a.addDocument(name, f, nil, true)
}

func (a *mobileApp) addDocument(name string, f textfile.File, original *mobileOriginal, imported bool) {
	d := &mobileNote{mobileRecord: mobileRecord{ID: newID(), Body: newID(), Modified: time.Now(),
		Name: name, Text: f.Text, Encoding: f.Encoding, EOL: f.EOL, Preview: isMarkdown(name)}, original: original}
	a.notes = append(a.notes, d)
	a.imported = nil
	if imported {
		a.imported = d
	}
	a.list.Update(inc)
	a.open(d)
}

func mobileFilename(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, mobileExcerpt(name))
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "Untitled"
	}
	if filepath.Ext(name) == "" {
		name += ".txt"
	}
	return name
}

func (a *mobileApp) export(d *mobileNote) {
	if a.picker.Peek() {
		return
	}
	a.picker.Set(true)
	a.capture()
	post, win := a.post, a.ws.win
	file, name := d.editor.content(), mobileFilename(d.title())
	go func() {
		destination, err := exportMobileCopy(win, file, name)
		post(func() {
			a.picker.Set(false)
			if err != nil {
				a.toast("Export failed: " + err.Error())
			} else if destination != "" {
				a.toast("Exported a copy")
			}
		})
	}()
}

func exportMobileCopy(win *mygo.Window, f textfile.File, name string) (string, error) {
	data, err := textfile.Encode(f)
	if err != nil {
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageWarning,
			Message: fmt.Sprintf("Some characters can’t be saved in %s.", textfile.EncodingByID(f.Encoding).Label),
			Buttons: []string{"Export as UTF-8", "Cancel"}, CancelButton: 1})
		if err != nil || answer.Button != 0 {
			return "", err
		}
		f.Encoding = textfile.DefaultEncoding
		data, err = textfile.Encode(f)
		if err != nil {
			return "", err
		}
	}
	dir, err := os.MkdirTemp("", "notepad-export-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(dir)
	path := filepath.Join(dir, name)
	defer os.Remove(path)
	if err = os.WriteFile(path, data, 0600); err != nil {
		return "", err
	}
	return mygo.Dialog.SaveCopy(path, name)
}
