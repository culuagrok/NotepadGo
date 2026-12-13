package app

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"notepad/internal/documents"
	"notepad/internal/textfile"
)

type mobileOriginal struct {
	name, token, digest string
}

// File-open events may precede the window, the library load, or completion
// of another picker. Serialize them on the UI thread, in arrival order.
func (a *mobileApp) receive() {
	if a.store == nil || a.post == nil || a.picker.Peek() {
		return
	}
	if len(a.incoming) > 0 {
		path := a.incoming[0]
		a.incoming = a.incoming[1:]
		a.readDocument("open", path)
	} else if a.pending {
		a.pending = false
		if runtime.GOOS == "ios" {
			a.readInbox()
		} else {
			a.readDocument("next", "")
		}
	}
}

func (a *mobileApp) openDocument() { a.readDocument("pick", "") }

func (a *mobileApp) readDocument(method, path string) {
	if a.picker.Peek() {
		return
	}
	a.picker.Set(true)
	post := a.post
	go func() {
		doc, err := documents.Read(method, path)
		var file textfile.File
		var original *mobileOriginal
		if err == nil && doc != nil {
			file, original, err = decodeDocument(doc)
		}
		post(func() {
			a.picker.Set(false)
			if method == "next" && doc != nil {
				a.pending = true
			}
			switch {
			case err != nil:
				a.toast("Couldn’t open document: " + err.Error())
			case doc != nil:
				name := ""
				if doc.Text == nil {
					name = filepath.Base(doc.Name)
				}
				a.addDocument(name, file, original, false)
				if original != nil {
					a.toast("Editing a copy. Use More → Save to original to update the file.")
				} else if doc.Text == nil {
					a.toast("Read-only file. Use Export a copy to save edits.")
				}
			}
			a.receive()
		})
	}()
}

func decodeDocument(doc *documents.Document) (textfile.File, *mobileOriginal, error) {
	if doc.Text != nil {
		if strings.TrimSpace(*doc.Text) == "" || len(*doc.Text) > 4<<20 {
			return textfile.File{}, nil, errors.New("shared text is empty or too large")
		}
		return textfile.File{Text: textfile.NormalizeLineEndings(*doc.Text), Encoding: "utf-8", EOL: "lf"}, nil, nil
	}
	if len(doc.Data) > 4<<20 {
		return textfile.File{}, nil, errors.New("file exceeds 4 MiB")
	}
	f, err := textfile.Decode(doc.Data)
	if err == nil && strings.ContainsRune(f.Text, 0) {
		return textfile.File{}, nil, errors.New("this appears to be a binary file")
	}
	if err != nil || doc.Token == "" {
		return f, nil, err
	}
	return f, &mobileOriginal{filepath.Base(doc.Name), doc.Token, documents.Digest(doc.Data)}, nil
}

func (a *mobileApp) saveOriginal(d *mobileNote) {
	if d.original == nil || d != a.active.Peek() || a.picker.Peek() {
		return
	}
	a.checkpoint()
	file, original, post := d.editor.content(), *d.original, a.post
	a.picker.Set(true)
	go func() {
		data, err := textfile.Encode(file)
		if err == nil {
			err = documents.Save(original.token, original.digest, data)
		}
		digest := documents.Digest(data)
		post(func() {
			a.picker.Set(false)
			if err != nil {
				a.toast("Couldn’t update file: " + err.Error() + ". Export a copy instead.")
				return
			}
			d.original.digest = digest
			if d.editor.content().Text != file.Text {
				a.toast("Saved to " + original.name + ". Newer edits are still local.")
			} else {
				a.toast("Saved to " + original.name)
			}
		})
	}()
}

func (a *mobileApp) shareText(d *mobileNote) {
	if a.picker.Peek() || d != a.active.Peek() {
		return
	}
	a.capture()
	body, post := d.editor.content().Text, a.post
	if body == "" {
		a.toast("This note is empty.")
		return
	}
	// Android sends text as UTF-16 through a size-limited Binder transaction.
	if runtime.GOOS == "android" && len(body) > 200<<10 {
		a.toast("This note is too large to share as text. Export a copy instead.")
		return
	}
	a.picker.Set(true)
	go func() {
		err := mygo.Share(mygo.ShareOptions{Text: body})
		post(func() {
			a.picker.Set(false)
			if err != nil {
				a.toast("Couldn’t share text: " + err.Error())
			}
		})
	}()
}
