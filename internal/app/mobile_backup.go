package app

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"notepad/internal/textfile"
)

const (
	mobileBackupFormat        = "mygo-notepad-mobile-backup"
	mobileBackupFormatVersion = 1
	backupMaxNameBytes        = 4096
	backupPreviewRowLimit     = 50
)

type backupParseLimits struct {
	maxArchiveBytes, maxManifestBytes, maxNoteBytes, maxTotalUncompBytes int64
	maxEntries, maxNotes                                                 int
}

var defaultBackupLimits = backupParseLimits{128 << 20, 8 << 20, 8 << 20, 64 << 20, 10000, 5000}

type mobileBackupManifest struct {
	Version    int            `json:"version"`
	Format     string         `json:"format"`
	ExportedAt time.Time      `json:"exportedAt"`
	Active     string         `json:"active,omitempty"`
	Notes      []mobileRecord `json:"notes"`
}

type mobileBackupSummary struct{ Total, Trash int }

type mobileBackupArchive struct {
	SourceName, ActiveID string
	ExportedAt           time.Time
	Notes                []mobileRecord
	Summary              mobileBackupSummary
}

type mobileBackupHooks struct {
	openDialog func(mygo.OpenDialogOptions) ([]string, error)
	saveCopy   func(path, name string) (string, error)
	now        func() time.Time
}

type mobileBackupController struct {
	hooks         mobileBackupHooks
	open          *ui.Signal[bool]
	busy, errText *ui.Signal[string]
	preview       *ui.Signal[*mobileBackupArchive]
	pending       *mobileBackupSummary
	saveFailed    bool
}

func clampUTF8Offset(str string, pos int) int {
	pos = min(max(pos, 0), len(str))
	for pos > 0 && pos < len(str) && !utf8.RuneStart(str[pos]) {
		pos--
	}
	return pos
}

func freshMobileID(used map[string]bool) string {
	for {
		if id := newID(); !used[id] {
			used[id] = true
			return id
		}
	}
}

func sanitizeNoteRecord(n mobileRecord, now time.Time) mobileRecord {
	if textfile.EncodingByID(n.Encoding).ID != n.Encoding {
		n.Encoding = textfile.DefaultEncoding
	}
	if textfile.LineEndingByID(n.EOL).ID != n.EOL {
		n.EOL = "lf"
	}
	n.Text = strings.ToValidUTF8(textfile.NormalizeLineEndings(n.Text), "\uFFFD")
	n.Name = strings.ToValidUTF8(n.Name, "\uFFFD")
	if len(n.Name) > backupMaxNameBytes {
		n.Name = mobileExcerpt(n.Name)
	}
	if n.Modified.IsZero() {
		n.Modified = now
	}
	if math.IsNaN(n.Scroll) || math.IsInf(n.Scroll, 0) || n.Scroll < 0 {
		n.Scroll = 0
	}
	n.Anchor, n.Head = clampUTF8Offset(n.Text, n.Anchor), clampUTF8Offset(n.Text, n.Head)
	return n
}

func writeMobileBackupZIP(w io.Writer, data mobileSnapshot, now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}
	nowUTC := now.UTC()
	limits := defaultBackupLimits
	if len(data.Notes) > limits.maxNotes {
		return errors.New("too many notes for one backup")
	}
	var total int64
	usedIDs, usedBodies := make(map[string]bool, len(data.Notes)), make(map[string]bool, len(data.Notes))
	keepOrFresh := func(id string, used map[string]bool) string {
		if low := strings.ToLower(id); validMobileID(id) && !used[low] {
			used[low] = true
			return id
		}
		return freshMobileID(used)
	}
	manifest := mobileBackupManifest{
		Version: mobileBackupFormatVersion, Format: mobileBackupFormat,
		ExportedAt: nowUTC, Active: data.Active, Notes: make([]mobileRecord, 0, len(data.Notes)),
	}
	for _, n := range data.Notes {
		n = sanitizeNoteRecord(n, nowUTC)
		if int64(len(n.Text)) > limits.maxNoteBytes {
			return errors.New("a note exceeds the 8 MiB backup limit")
		}
		total += int64(len(n.Text))
		n.ID, n.Body, n.Modified = keepOrFresh(n.ID, usedIDs), keepOrFresh(n.Body, usedBodies), n.Modified.UTC()
		manifest.Notes = append(manifest.Notes, n)
	}
	mb, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if size := int64(len(mb)) + 1; size > limits.maxManifestBytes || total+size > limits.maxTotalUncompBytes {
		return errors.New("library exceeds the backup size limit")
	}
	zw := zip.NewWriter(w)
	put := func(name string, mod time.Time, b []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: mod}
		h.SetMode(0o644)
		ew, err := zw.CreateHeader(h)
		if err == nil {
			_, err = ew.Write(b)
		}
		return err
	}
	if err = put("manifest.json", nowUTC, append(mb, '\n')); err != nil {
		return err
	}
	for _, n := range manifest.Notes {
		if err = put("notes/"+n.Body+".txt", n.Modified, []byte(n.Text)); err != nil {
			return err
		}
	}
	return zw.Close()
}

func exportMobileBackupCopy(data mobileSnapshot, now time.Time, saveCopy func(path, name string) (string, error)) (string, error) {
	if saveCopy == nil {
		saveCopy = mygo.Dialog.SaveCopy
	}
	if now.IsZero() {
		now = time.Now()
	}
	name := fmt.Sprintf("notepad-backup-%s.zip", now.Format("2006-01-02-150405"))
	dir, err := os.MkdirTemp("", "notepad-backup-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	tmpPath := filepath.Join(dir, name)
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if err = writeMobileBackupZIP(f, data, now); err == nil {
		err = f.Sync()
	}
	if err = cmp.Or(err, f.Close()); err != nil {
		return "", err
	}
	return saveCopy(tmpPath, name)
}

func openMobileBackupZIP(filePath string) (mobileBackupArchive, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return mobileBackupArchive{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return mobileBackupArchive{}, cmp.Or(err, errors.New("selected path is not a regular file"))
	}
	archive, err := parseMobileBackupZIPWithLimits(f, info.Size(), defaultBackupLimits)
	archive.SourceName = filepath.Base(filePath)
	return archive, err
}

func parseMobileBackupZIPWithLimits(r io.ReaderAt, size int64, lim backupParseLimits) (mobileBackupArchive, error) {
	if size <= 0 || size > lim.maxArchiveBytes {
		return mobileBackupArchive{}, errors.New("backup file is empty or exceeds size limit")
	}
	zr, err := zip.NewReader(r, size)
	if err != nil || len(zr.File) == 0 || len(zr.File) > lim.maxEntries {
		return mobileBackupArchive{}, cmp.Or(err, errors.New("invalid backup ZIP archive"))
	}
	var manifestFile *zip.File
	bodyFiles, seenPaths := map[string]*zip.File{}, make(map[string]bool, len(zr.File))
	for _, f := range zr.File {
		mode := f.Mode()
		trimmed, isDir := strings.CutSuffix(f.Name, "/")
		if f.Flags&0x1 != 0 || mode&fs.ModeSymlink != 0 || f.Name == "" ||
			strings.ContainsAny(f.Name, "\\\x00") || strings.HasPrefix(f.Name, "/") ||
			trimmed == "" || path.Clean(trimmed) != trimmed ||
			strings.Contains("/"+trimmed+"/", "/../") || strings.Contains("/"+trimmed+"/", "/./") {
			return mobileBackupArchive{}, fmt.Errorf("unsafe archive entry %q", f.Name)
		}
		if low := strings.ToLower(trimmed); seenPaths[low] {
			return mobileBackupArchive{}, fmt.Errorf("duplicate archive entry %q", trimmed)
		} else {
			seenPaths[low] = true
		}
		if isDir || mode.IsDir() {
			if trimmed != "notes" {
				return mobileBackupArchive{}, fmt.Errorf("unexpected directory %q", f.Name)
			}
			continue
		}
		if mode&^fs.ModePerm != 0 {
			return mobileBackupArchive{}, fmt.Errorf("unsupported file type %q", trimmed)
		}
		if trimmed == "manifest.json" {
			manifestFile = f
			continue
		}
		bodyID, ok := strings.CutPrefix(trimmed, "notes/")
		bodyID, okTxt := strings.CutSuffix(bodyID, ".txt")
		if !ok || !okTxt || strings.Contains(bodyID, "/") || !validMobileID(bodyID) {
			return mobileBackupArchive{}, fmt.Errorf("unexpected archive file %q", trimmed)
		}
		bodyFiles[trimmed] = f
	}
	if manifestFile == nil {
		return mobileBackupArchive{}, errors.New("backup archive is missing manifest.json")
	}
	var totalRead int64
	readEntry := func(f *zip.File, maxEntry int64) ([]byte, error) {
		rem := lim.maxTotalUncompBytes - totalRead
		if rem < 0 || f.UncompressedSize64 > uint64(maxEntry) || f.UncompressedSize64 > uint64(rem) {
			return nil, fmt.Errorf("entry %q exceeds size limit", f.Name)
		}
		limit := min(maxEntry, rem)
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, limit+1))
		if err != nil || int64(len(b)) > limit {
			return nil, cmp.Or(err, fmt.Errorf("entry %q exceeds size limit", f.Name))
		}
		totalRead += int64(len(b))
		return b, nil
	}
	mb, err := readEntry(manifestFile, lim.maxManifestBytes)
	if err != nil {
		return mobileBackupArchive{}, err
	}
	var manifest mobileBackupManifest
	dec := json.NewDecoder(bytes.NewReader(mb))
	if err = dec.Decode(&manifest); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return mobileBackupArchive{}, errors.New("invalid backup manifest")
	}
	if manifest.Format != mobileBackupFormat || manifest.Version != mobileBackupFormatVersion || len(manifest.Notes) > lim.maxNotes {
		return mobileBackupArchive{}, errors.New("ZIP file is not a supported Notes backup")
	}
	seenIDs, seenBodies := make(map[string]bool, len(manifest.Notes)), make(map[string]bool, len(manifest.Notes))
	archive := mobileBackupArchive{ExportedAt: manifest.ExportedAt, ActiveID: manifest.Active, Notes: make([]mobileRecord, 0, len(manifest.Notes))}
	for i, n := range manifest.Notes {
		lowID, lowBody := strings.ToLower(n.ID), strings.ToLower(n.Body)
		if !validMobileID(n.ID) || seenIDs[lowID] || !validMobileID(n.Body) || seenBodies[lowBody] ||
			!utf8.ValidString(n.Name) || len(n.Name) > backupMaxNameBytes ||
			textfile.EncodingByID(n.Encoding).ID != n.Encoding || textfile.LineEndingByID(n.EOL).ID != n.EOL ||
			math.IsNaN(n.Scroll) || math.IsInf(n.Scroll, 0) || n.Scroll < 0 {
			return mobileBackupArchive{}, fmt.Errorf("backup note %d has invalid metadata", i+1)
		}
		seenIDs[lowID], seenBodies[lowBody] = true, true
		entryPath := "notes/" + n.Body + ".txt"
		bf := bodyFiles[entryPath]
		if bf == nil {
			return mobileBackupArchive{}, fmt.Errorf("missing content for note %q", n.ID)
		}
		delete(bodyFiles, entryPath)
		raw, err := readEntry(bf, lim.maxNoteBytes)
		if err != nil || !utf8.Valid(raw) {
			return mobileBackupArchive{}, fmt.Errorf("invalid content for note %q", n.ID)
		}
		n.Text = textfile.NormalizeLineEndings(string(raw))
		if n.Modified.IsZero() {
			n.Modified = manifest.ExportedAt
		}
		n.Anchor, n.Head = clampUTF8Offset(n.Text, n.Anchor), clampUTF8Offset(n.Text, n.Head)
		archive.Notes = append(archive.Notes, n)
		archive.Summary.Total++
		if n.Trash {
			archive.Summary.Trash++
		}
	}
	if len(bodyFiles) > 0 {
		return mobileBackupArchive{}, errors.New("backup archive contains unreferenced note files")
	}
	return archive, nil
}

func buildRestoredMobileNotes(existing []*mobileNote, draft *mobileNote, archive mobileBackupArchive, now time.Time) []*mobileNote {
	if now.IsZero() {
		now = time.Now()
	}
	usedIDs, usedBodies := make(map[string]bool, len(existing)+len(archive.Notes)+1), make(map[string]bool, len(existing)+len(archive.Notes)+1)
	mark := func(id, body string) { usedIDs[strings.ToLower(id)], usedBodies[strings.ToLower(body)] = true, true }
	for _, n := range existing {
		if n != nil {
			mark(n.ID, n.Body)
		}
	}
	if draft != nil {
		mark(draft.ID, draft.Body)
	}
	for _, bn := range archive.Notes {
		mark(bn.ID, bn.Body)
	}
	out := make([]*mobileNote, 0, len(archive.Notes))
	for _, rec := range archive.Notes {
		rec = sanitizeNoteRecord(rec, now)
		rec.ID, rec.Body = freshMobileID(usedIDs), freshMobileID(usedBodies)
		out = append(out, &mobileNote{mobileRecord: rec})
	}
	return out
}

func formatBackupCountSummary(m mobileBackupSummary) string {
	unit := "notes"
	if m.Total == 1 {
		unit = "note"
	}
	if m.Trash == 0 {
		return fmt.Sprintf("%d %s", m.Total, unit)
	}
	return fmt.Sprintf("%d %s (%d active, %d in Trash)", m.Total, unit, m.Total-m.Trash, m.Trash)
}

func (a *mobileApp) backupCtrl() *mobileBackupController {
	if a.backup == nil {
		a.backup = &mobileBackupController{open: ui.NewSignal(false), busy: ui.NewSignal(""), errText: ui.NewSignal(""), preview: ui.NewSignal[*mobileBackupArchive](nil)}
	}
	return a.backup
}

func (a *mobileApp) backupSummary() (m mobileBackupSummary) {
	for _, d := range a.notes {
		m.Total++
		if d.Trash {
			m.Trash++
		}
	}
	return m
}

func (a *mobileApp) backupNow() time.Time {
	if a.backup != nil && a.backup.hooks.now != nil {
		return a.backup.hooks.now()
	}
	return time.Now()
}

func (a *mobileApp) startBackupExport() {
	ctrl := a.backupCtrl()
	if a.picker.Peek() || ctrl.busy.Peek() != "" {
		return
	}
	a.capture()
	data, summary, now, saveCopy, post := a.snapshot(), a.backupSummary(), a.backupNow(), ctrl.hooks.saveCopy, a.post
	a.picker.Set(true)
	ctrl.errText.Set("")
	ctrl.busy.Set("Preparing backup…")
	go func() {
		dest, err := exportMobileBackupCopy(data, now, saveCopy)
		post(func() {
			a.picker.Set(false)
			ctrl.busy.Set("")
			if err != nil {
				msg := "Backup failed: " + err.Error()
				ctrl.errText.Set(msg)
				a.toast(msg)
			} else if dest != "" {
				ctrl.open.Set(false)
				a.toast("Backup saved (" + formatBackupCountSummary(summary) + ")")
			}
		})
	}()
}

func (a *mobileApp) startBackupRestorePick() {
	ctrl := a.backupCtrl()
	if a.picker.Peek() || ctrl.busy.Peek() != "" {
		return
	}
	openDialog, win, post := ctrl.hooks.openDialog, a.ws.win, a.post
	if openDialog == nil {
		openDialog = mygo.Dialog.Open
	}
	a.picker.Set(true)
	ctrl.errText.Set("")
	ctrl.preview.Set(nil)
	ctrl.busy.Set("Reading backup…")
	go func() {
		paths, err := openDialog(mygo.OpenDialogOptions{
			Parent: win, Title: "Choose a backup ZIP",
			Filters: []mygo.FileFilter{{Name: "Notes backup (.zip)", Extensions: []string{"zip"}, MIMETypes: []string{"application/zip"}}},
		})
		var archive mobileBackupArchive
		chosen := err == nil && len(paths) > 0
		if chosen {
			archive, err = openMobileBackupZIP(paths[0])
		}
		post(func() {
			a.picker.Set(false)
			ctrl.busy.Set("")
			if err != nil {
				msg := "Couldn’t read backup: " + err.Error()
				ctrl.errText.Set(msg)
				ctrl.open.Set(true)
				a.toast(msg)
			} else if chosen {
				staged := archive
				ctrl.preview.Set(&staged)
				ctrl.open.Set(true)
			}
		})
	}()
}

func (a *mobileApp) confirmBackupRestore() {
	ctrl := a.backupCtrl()
	staged := ctrl.preview.Peek()
	if ctrl.busy.Peek() != "" || staged == nil || len(staged.Notes) == 0 {
		return
	}
	a.capture()
	a.notes = append(a.notes, buildRestoredMobileNotes(a.notes, a.draft, *staged, a.backupNow())...)
	a.list.Update(inc)
	summary := staged.Summary
	if ctrl.pending != nil && ctrl.saveFailed {
		summary.Total += ctrl.pending.Total
		summary.Trash += ctrl.pending.Trash
	}
	ctrl.preview.Set(nil)
	ctrl.errText.Set("")
	if a.store == nil {
		ctrl.pending, ctrl.saveFailed = nil, false
		ctrl.open.Set(false)
		a.toast("Restored " + formatBackupCountSummary(summary) + ". Existing notes unchanged.")
		return
	}
	ctrl.pending, ctrl.saveFailed = &summary, false
	ctrl.busy.Set("Saving restored notes…")
	a.checkpoint()
}

func (a *mobileApp) backupSaved(err error) {
	ctrl := a.backup
	if ctrl == nil || ctrl.pending == nil {
		return
	}
	summary := *ctrl.pending
	if err != nil {
		ctrl.saveFailed = true
		ctrl.busy.Set("")
		ctrl.errText.Set(fmt.Sprintf("Restored %s in memory, but couldn’t save on device: %v", formatBackupCountSummary(summary), err))
		a.toast("Couldn’t save restored notes on device. Tap Retry to try again.")
		return
	}
	wasFailed := ctrl.saveFailed
	ctrl.pending, ctrl.saveFailed = nil, false
	ctrl.busy.Set("")
	ctrl.errText.Set("")
	ctrl.open.Set(false)
	if wasFailed {
		a.toast("Saved restored notes on device (" + formatBackupCountSummary(summary) + ")")
	} else {
		a.toast("Restored " + formatBackupCountSummary(summary) + ". Existing notes unchanged.")
	}
}

func (a *mobileApp) backupSheet() func() {
	ctrl := a.backupCtrl()
	disabled := func() bool { return a.picker.Get() || ctrl.busy.Get() != "" }
	mobileSheet(ctrl.open, "Backup & Restore", func() {
		ui.Show(func() bool { return ctrl.busy.Get() != "" }, func() {
			ui.Text(ctrl.busy).Role(ui.RoleStatus).Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(12), s.Background(s.Palette.Accent.Alpha(.1)), s.FontWeight(s.Semibold))
		})
		ui.Show(func() bool { return ctrl.errText.Get() != "" }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(12), s.Gap(8), s.Background(s.Palette.Danger.Alpha(.1))).Children(func() {
				ui.Text(ctrl.errText).Role(ui.RoleStatus).Style(s.TextColor(s.Palette.Danger))
				ui.Show(func() bool { return a.failed.Get() && ctrl.pending != nil }, func() {
					sheetAction("Retry save on device", func() {
						if a.store != nil && ctrl.pending != nil {
							ctrl.busy.Set("Saving restored notes…")
							a.checkpoint()
						}
					}).Disabled(disabled)
				})
			})
		})
		ui.DynamicOn(ctrl.preview.Get, func(staged *mobileBackupArchive) {
			if staged == nil {
				ui.Text(func() string {
					a.list.Get()
					if m := a.backupSummary(); m.Total > 0 {
						return "On this device: " + formatBackupCountSummary(m)
					}
					return "On this device: no notes yet"
				}).Style(s.TextColor(s.Palette.TextMuted), s.Padding(4, 6))
				ui.Text("The ZIP includes all notes and Trash. It’s unencrypted, so keep it private. Restoring adds copies and leaves existing notes unchanged.").Style(s.TextColor(s.Palette.TextMuted), s.Padding(0, 6, 8, 6))
				sheetAction("Export backup (.zip)", a.startBackupExport).Disabled(disabled)
				sheetAction("Restore from backup (.zip)…", a.startBackupRestorePick).Disabled(disabled)
				return
			}
			ui.Text(cmp.Or(staged.SourceName, "Backup preview")).Style(s.FontWeight(s.Semibold), s.FontSize(17), s.Padding(4, 6, 0, 6))
			meta := "Contains: " + formatBackupCountSummary(staged.Summary)
			if !staged.ExportedAt.IsZero() {
				meta += "\nCreated: " + staged.ExportedAt.Local().Format("Jan 2, 2006 15:04")
			}
			ui.Text(meta).Style(s.TextColor(s.Palette.TextMuted), s.Padding(0, 6))
			ui.Text("Notes will be imported as new copies with fresh IDs. Existing notes and edits won’t be overwritten.").Style(s.TextColor(s.Palette.TextMuted), s.Padding(4, 6, 8, 6))
			if len(staged.Notes) == 0 {
				ui.Text("This backup contains no notes to restore.").Style(s.TextColor(s.Palette.TextMuted), s.Padding(6))
			} else {
				limit := min(len(staged.Notes), backupPreviewRowLimit)
				ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(0, 0, 8, 0)).Children(func() {
					for _, n := range staged.Notes[:limit] {
						d, tags := mobileNote{mobileRecord: n}, make([]string, 0, 5)
						if n.Trash {
							tags = append(tags, "Trash")
						}
						if n.Pinned {
							tags = append(tags, "Pinned")
						}
						if n.Paper {
							tags = append(tags, "Paper")
						}
						if n.Preview {
							tags = append(tags, "Preview")
						}
						if !n.Modified.IsZero() {
							tags = append(tags, n.Modified.Local().Format("Jan 2, 2006"))
						}
						ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10), s.Background(s.Palette.Surface), s.Gap(2)).Children(func() {
							ui.Text(d.title()).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
							if len(tags) > 0 {
								ui.Text(strings.Join(tags, " · ")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
							}
						})
					}
					if extra := len(staged.Notes) - limit; extra > 0 {
						ui.Text(fmt.Sprintf("…and %d more notes", extra)).Style(s.TextColor(s.Palette.TextMuted), s.Padding(4, 6))
					}
				})
			}
			sheetAction("Restore copies", a.confirmBackupRestore).Disabled(func() bool { return disabled() || len(staged.Notes) == 0 }).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
			sheetAction("Cancel", func() { ctrl.preview.Set(nil); ctrl.errText.Set("") }).Disabled(disabled)
		})
	})
	return func() {
		if ctrl.busy.Peek() == "" && !ctrl.saveFailed {
			ctrl.errText.Set("")
		}
		ctrl.open.Set(true)
	}
}
