package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"notepad/internal/textfile"
)

// What the session does so that no text is lost to a crash, a power cut or
// a damaged file:
//
//   - A save writes the file in place, so while it runs the text is kept in
//     saving/<id>.txt too. One left there was cut short: the next launch
//     opens its text in the tab, unsaved.
//   - A backup is removed only once this run wrote it or took it into a tab.
//     One that no tab of the session has comes back in a tab of its own.
//   - session.json as the last launch read it is kept as session.json.bak,
//     which stands in for a damaged one. The damaged one is kept as well.

// recovery is what the launch had to recover, to tell the user.
type recovery struct {
	damaged string   // the damaged session.json, where it is kept
	earlier bool     // session.json.bak stood in for it
	cut     []string // the files whose save was cut short
	notes   int      // the tabs made of backups no tab had
	unread  string   // the folder of backups that can't be read, "" for none
}

// message tells of r, "" when there is nothing to tell.
func (r recovery) message() (message, detail string) {
	var parts []string
	if len(r.cut) > 0 {
		parts = append(parts, "Saving was cut short for “"+strings.Join(r.cut, "”, “")+"”. The full text is back in its tab, unsaved: look it over and save it again.")
	}
	switch {
	case r.notes == 1:
		parts = append(parts, "An unsaved text that belonged to no tab is back in a tab named “"+recoveredName+"”.")
	case r.notes > 1:
		parts = append(parts, fmt.Sprintf("%d unsaved texts that belonged to no tab are back in tabs named “%s”.", r.notes, recoveredName))
	}
	if r.earlier && r.damaged == "" {
		parts = append(parts, "The list of open tabs was missing, so the one from the launch before was used: tabs opened since are missing.")
	}
	if r.damaged != "" {
		if r.earlier {
			parts = append(parts, "The list of open tabs could not be read, so the one from the launch before was used: tabs opened since are missing. The unreadable list is kept:\n"+r.damaged)
		} else {
			parts = append(parts, "The list of open tabs could not be read, so files that were open are not. The unreadable list is kept:\n"+r.damaged)
		}
	}
	if r.unread != "" {
		parts = append(parts, "Some unsaved text could not be read. It is kept in:\n"+r.unread)
	}
	if len(parts) == 0 {
		return "", ""
	}
	message = "NotepadGo recovered unsaved work."
	if len(r.cut) == 0 && r.notes == 0 {
		message = "Some of your tabs could not be restored."
	}
	return message, strings.Join(parts, "\n\n")
}

// recoveredName names the tabs of backups no tab had.
const recoveredName = "Recovered"

// ---- The list of tabs ----

func (s *session) listPath() string { return filepath.Join(s.dir, "session.json") }

// readList reads a list of tabs. Another program, as a virus scanner, may
// hold the file for a moment: it is tried again for a while.
func readList(path string) (d sessionData, raw []byte, err error) {
	for try := 0; ; try++ {
		raw, err = os.ReadFile(path)
		if err == nil || errors.Is(err, fs.ErrNotExist) || try == 5 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err == nil {
		err = json.Unmarshal(raw, &d)
	}
	if err != nil {
		return sessionData{}, raw, err
	}
	if len(d.Windows) == 0 && len(d.Tabs) > 0 {
		d.Windows = []sessionWindow{{Active: d.Active, Tabs: d.Tabs}} // version 1
	}
	return d, raw, nil
}

// load reads the session; one never written is empty. A damaged one is put
// aside, and the one of the launch before is read in its place.
func (s *session) load() (sessionData, recovery) {
	var r recovery
	d, raw, err := readList(s.listPath())
	bak := s.listPath() + ".bak"
	switch {
	case err == nil:
		if len(d.Windows) > 0 {
			if err := writeAtomic(bak, raw); err != nil {
				log.Println("session:", err)
			}
		}
		return d, r
	case errors.Is(err, fs.ErrNotExist):
		// None yet, or the launch that put a damaged one aside died before
		// it wrote its own.
		d, _, err = readList(bak)
		r.earlier = err == nil
		return d, r
	}
	log.Println("session:", err)
	r.damaged = filepath.Join(s.dir, "session-damaged-"+time.Now().Format("20060102-150405")+".json")
	if err := os.Rename(s.listPath(), r.damaged); err != nil {
		log.Println("session:", err)
		r.damaged = s.listPath()
	}
	d, _, err = readList(bak)
	r.earlier = err == nil
	return d, r
}

// ---- Saves cut short ----

// savingFile heads a file of saving, before the text: what the save writes.
type savingFile struct {
	Path     string `json:"path"`
	Encoding string `json:"encoding"`
	EOL      string `json:"eol"`
}

func (s *session) savingDir() string { return filepath.Join(s.dir, "saving") }

// guard keeps what a save of the tab id is about to write to path, until
// done is called. A save goes on without it when it can't be kept.
func (s *session) guard(id, path string, f textfile.File) (done func()) {
	if s == nil {
		return func() {}
	}
	keep := filepath.Join(s.savingDir(), id+".txt")
	head, err := json.Marshal(savingFile{path, f.Encoding, f.EOL})
	s.mu.Lock()
	delete(s.over, id)
	s.mu.Unlock()
	if err == nil {
		err = os.MkdirAll(s.savingDir(), 0o700)
	}
	if err == nil {
		err = writeAtomic(keep, append(append(head, '\n'), f.Text...))
	}
	if err != nil {
		log.Println("session:", err)
		return func() {}
	}
	return func() {
		if err := os.Remove(keep); err != nil {
			log.Println("session:", err) // another program has it: the next store tries again
			s.mu.Lock()
			s.over[id] = true
			s.mu.Unlock()
		}
	}
}

// resume puts the text of the saves that were cut short in d, as unsaved
// changes of their tabs, and returns the names of their files. The files
// stay as they are.
func (s *session) resume(d *sessionData) (cut []string) {
	entries, _ := os.ReadDir(s.savingDir())
	for _, e := range entries {
		keep := filepath.Join(s.savingDir(), e.Name())
		id, ok := strings.CutSuffix(e.Name(), ".txt")
		if !ok { // a save cut short before it touched its file
			os.Remove(keep)
			continue
		}
		b, err := os.ReadFile(keep)
		var to savingFile
		head, text, _ := bytes.Cut(b, []byte{'\n'})
		if err == nil {
			err = json.Unmarshal(head, &to)
		}
		if err != nil {
			log.Println("session:", err)
			continue
		}
		want, err := textfile.Encode(textfile.File{Text: string(text), Encoding: to.Encoding, EOL: to.EOL})
		if err == nil {
			if got, err := os.ReadFile(to.Path); err == nil && bytes.Equal(got, want) {
				os.Remove(keep) // it was written whole
				continue
			}
		}
		// A later backup has what was typed as the file was saved. It can also
		// be of a moment before, written late: when the two differ, the text
		// saved gets a tab of its own (recoverStrays).
		into, later := s.backupPath(id), false
		if newer(into, keep) {
			if b, err := os.ReadFile(into); err != nil || !bytes.Equal(b, text) {
				into, later = s.backupPath(newID()), true
			}
		}
		if err := os.MkdirAll(s.backupDir(), 0o700); err != nil {
			log.Println("session:", err)
			continue
		}
		if err := writeAtomic(into, text); err != nil {
			log.Println("session:", err)
			continue
		}
		t := d.tab(id)
		if !later || !t.Edited {
			t.Encoding, t.EOL = to.Encoding, to.EOL
		}
		if t.Path != to.Path {
			t.Path, t.Stamp, t.SavedEncoding = to.Path, textfile.Stamp{}, ""
		} else if t.SavedEncoding != to.Encoding {
			t.SavedEncoding = "" // part of the file may be in either
		}
		t.Edited = true
		cut = append(cut, filepath.Base(to.Path))
		os.Remove(keep)
	}
	return cut
}

// tab is the tab id of d, added to a window with tabs when d has none.
func (d *sessionData) tab(id string) *sessionTab {
	at := -1
	for i := range d.Windows {
		for j := range d.Windows[i].Tabs {
			if t := &d.Windows[i].Tabs[j]; t.ID == id {
				return t
			}
		}
		if at < 0 && !d.Windows[i].Sticky {
			at = i
		}
	}
	if at < 0 {
		d.Windows = append(d.Windows, sessionWindow{})
		at = len(d.Windows) - 1
	}
	w := &d.Windows[at]
	w.Tabs = append(w.Tabs, sessionTab{ID: id, Preview: true})
	return &w.Tabs[len(w.Tabs)-1]
}

// newer reports whether the file a was written after b.
func newer(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && x.ModTime().After(y.ModTime())
}

// ---- Backups without a tab ----

// strays are the texts of the backups that no tab restored has, by their
// ids. unread tells that some can't be read; they stay.
func (s *session) strays() (texts map[string]string, unread bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	texts = map[string]string{}
	entries, _ := os.ReadDir(s.backupDir())
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".txt")
		if _, has := s.written[id]; !ok || has {
			continue
		}
		b, err := os.ReadFile(s.backupPath(id))
		switch {
		case err != nil:
			log.Println("session:", err)
			unread = true
		case len(b) == 0:
			s.written[id] = 0
		default:
			texts[id] = string(b)
		}
	}
	return texts, unread
}

// recoverStrays opens the backups that no tab restored has in tabs of the
// first window with tabs.
func (g *group) recoverStrays() {
	texts, unread := g.session.strays()
	if unread {
		g.recovered.unread = g.session.backupDir()
	}
	if len(texts) == 0 {
		return
	}
	var dst *workspace
	for _, w := range g.windows {
		if !w.sticky {
			dst = w
			break
		}
	}
	if dst == nil {
		dst = g.newWorkspace()
	}
	for id, text := range texts {
		n := newNote("", untitledFile(), textfile.Stamp{})
		n.id, n.name = id, recoveredName
		for i := 2; g.untitledTaken(n.name); i++ {
			n.name = fmt.Sprintf("%s %d", recoveredName, i)
		}
		n.setText(text)
		n.updateEdited()
		n.ws = dst
		dst.notes = append(dst.notes, n)
		g.session.wrote(id, n.rev)
		g.recovered.notes++
	}
}
