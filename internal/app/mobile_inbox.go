package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"notepad/internal/documents"
	"notepad/internal/textfile"
)

// The iOS extension deposits complete UTF-8 files in an App Group. Reuse
// their random IDs so a crash between index commit and cleanup is harmless.
func loadInbox(dir string) ([]*mobileNote, []string, error) {
	if dir == "" {
		return nil, nil, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var notes []*mobileNote
	var paths []string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".txt")
		if !ok || !validMobileID(id) || !entry.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
		f.Close()
		if err != nil || len(data) > 4<<20 || !utf8.Valid(data) {
			continue
		}
		modified := time.Now()
		if info, err := entry.Info(); err == nil {
			modified = info.ModTime()
		}
		notes = append(notes, &mobileNote{mobileRecord: mobileRecord{
			ID: id, Body: newID(), Encoding: "utf-8", EOL: "lf", Modified: modified,
			Text: textfile.NormalizeLineEndings(string(data)),
		}})
		paths = append(paths, path)
	}
	return notes, paths, nil
}

func (a *mobileApp) readInbox() {
	a.picker.Set(true)
	post := a.post
	go func() {
		dir, err := documents.ShareInbox()
		notes, files, readErr := loadInbox(dir)
		post(func() {
			a.picker.Set(false)
			if err != nil || readErr != nil {
				a.toast("Couldn’t read shared notes. Try opening the app again.")
			} else if len(files) > 0 {
				a.acceptInbox(notes, files)
			}
			a.receive()
		})
	}()
}

func (a *mobileApp) acceptInbox(notes []*mobileNote, files []string) {
	known := make(map[string]bool, len(a.notes))
	for _, d := range a.notes {
		known[d.ID] = true
	}
	var latest *mobileNote
	for _, d := range notes {
		if !known[d.ID] {
			a.notes = append(a.notes, d)
			if latest == nil || latest.Modified.Before(d.Modified) {
				latest = d
			}
		}
	}
	a.inboxFiles = files
	if latest != nil {
		a.list.Update(inc)
		a.open(latest)
	} else {
		a.checkpoint()
	}
}

func removeInboxFiles(files []string) {
	for _, path := range files {
		_ = os.Remove(path)
	}
}
