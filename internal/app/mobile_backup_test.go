package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func setTestBackupHooks(a *mobileApp, h mobileBackupHooks) { a.backupCtrl().hooks = h }

func makeRawZip(t *testing.T, fn func(zw *zip.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fn(zw)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func addZipEntry(t *testing.T, zw *zip.Writer, name string, data []byte) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
}

func TestMobileBackupBoundaries(t *testing.T) {
	const text = "Hội An 🍜"
	if clampUTF8Offset(text, len(text)) != len(text) || clampUTF8Offset(text, len(text)-1) != len(text)-4 {
		t.Fatal("invalid caret at or near end of Unicode note")
	}
	var buf bytes.Buffer
	tooLarge := mobileRecord{Text: strings.Repeat("x", int(defaultBackupLimits.maxNoteBytes)+1)}
	if writeMobileBackupZIP(&buf, mobileSnapshot{Notes: []mobileRecord{tooLarge}}, time.Now()) == nil {
		t.Fatal("export produced an archive too large to restore")
	}
}

func TestMobileBackupRoundTripMetadataAndTrash(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)
	t1 := now.Add(-48 * time.Hour)
	t2 := now.Add(-2 * time.Hour)
	t3 := now.Add(-15 * time.Minute)

	snap := mobileSnapshot{
		Version: 1,
		Active:  "0123456789abcdef",
		Notes: []mobileRecord{
			{
				ID:       "0123456789abcdef",
				Body:     "fedcba9876543210",
				Name:     "Hội An weekend.md",
				Encoding: "utf-8",
				EOL:      "lf",
				Modified: t1,
				Pinned:   true,
				Trash:    false,
				Paper:    false,
				Preview:  true,
				Anchor:   3,
				Head:     10,
				Scroll:   42.5,
				Text:     "# Hội An\n朝の散歩 · coffee",
			},
			{
				ID:       "1111111111111111",
				Body:     "2222222222222222",
				Name:     "",
				Encoding: "shift_jis",
				EOL:      "crlf",
				Modified: t2,
				Pinned:   false,
				Trash:    true,
				Paper:    true,
				Preview:  false,
				Anchor:   0,
				Head:     6,
				Scroll:   120,
				Text:     "日曜日\nMonday",
			},
			{
				ID:       "3333333333333333",
				Body:     "4444444444444444",
				Name:     "Legacy note.txt",
				Encoding: "windows-1252",
				EOL:      "cr",
				Modified: t3,
				Pinned:   false,
				Trash:    false,
				Paper:    false,
				Preview:  false,
				Anchor:   0,
				Head:     0,
				Scroll:   math.NaN(), // sanitized on export
				Text:     "café",
			},
		},
	}

	var buf bytes.Buffer
	if err := writeMobileBackupZIP(&buf, snap, now); err != nil {
		t.Fatalf("writeMobileBackupZIP: %v", err)
	}

	archive, err := parseMobileBackupZIPWithLimits(bytes.NewReader(buf.Bytes()), int64(buf.Len()), defaultBackupLimits)
	if err != nil {
		t.Fatalf("parseMobileBackupZIP: %v", err)
	}

	if !archive.ExportedAt.Equal(now) {
		t.Fatalf("exportedAt = %v, want %v", archive.ExportedAt, now)
	}
	if archive.ActiveID != snap.Active {
		t.Fatalf("activeID = %q, want %q", archive.ActiveID, snap.Active)
	}
	wantSummary := mobileBackupSummary{Total: 3, Trash: 1}
	if archive.Summary != wantSummary {
		t.Fatalf("summary = %+v, want %+v", archive.Summary, wantSummary)
	}
	if len(archive.Notes) != 3 {
		t.Fatalf("len(notes) = %d, want 3", len(archive.Notes))
	}

	// Verify note 0 (pinned + markdown preview + unicode + scroll/selection)
	got0 := archive.Notes[0]
	if got0.Name != "Hội An weekend.md" || got0.Encoding != "utf-8" || got0.EOL != "lf" ||
		!got0.Pinned || got0.Trash || got0.Paper || !got0.Preview ||
		got0.Anchor != 3 || got0.Head != 10 || got0.Scroll != 42.5 ||
		got0.Text != "# Hội An\n朝の散歩 · coffee" || !got0.Modified.Equal(t1) {
		t.Fatalf("note 0 mismatch: %+v", got0)
	}

	// Verify note 1 (Trash + Paper + empty name + shift_jis + crlf)
	got1 := archive.Notes[1]
	d1 := mobileNote{mobileRecord: got1}
	if got1.Name != "" || d1.title() != "日曜日" || got1.Encoding != "shift_jis" || got1.EOL != "crlf" ||
		got1.Pinned || !got1.Trash || !got1.Paper || got1.Preview ||
		got1.Anchor != 0 || got1.Head != 6 || got1.Scroll != 120 ||
		got1.Text != "日曜日\nMonday" || !got1.Modified.Equal(t2) {
		t.Fatalf("note 1 mismatch: %+v", got1)
	}

	// Verify note 2 (NaN scroll sanitized to 0, windows-1252 + cr)
	got2 := archive.Notes[2]
	if got2.Scroll != 0 || got2.Encoding != "windows-1252" || got2.EOL != "cr" || got2.Text != "café" {
		t.Fatalf("note 2 mismatch: %+v", got2)
	}

	// Empty library round-trip
	var emptyBuf bytes.Buffer
	if err := writeMobileBackupZIP(&emptyBuf, mobileSnapshot{Version: 1}, now); err != nil {
		t.Fatalf("empty export: %v", err)
	}
	emptyArchive, err := parseMobileBackupZIPWithLimits(bytes.NewReader(emptyBuf.Bytes()), int64(emptyBuf.Len()), defaultBackupLimits)
	if err != nil {
		t.Fatalf("empty parse: %v", err)
	}
	if emptyArchive.Summary.Total != 0 || len(emptyArchive.Notes) != 0 {
		t.Fatalf("empty archive: %+v", emptyArchive)
	}
}

func TestMobileBackupUntrustedZIPValidation(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	validManifestJSON := func(m mobileBackupManifest) []byte {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	baseNote := mobileRecord{
		ID:       "0123456789abcdef",
		Body:     "fedcba9876543210",
		Name:     "Note",
		Encoding: "utf-8",
		EOL:      "lf",
		Modified: now,
	}
	baseManifest := func(notes ...mobileRecord) mobileBackupManifest {
		return mobileBackupManifest{
			Version:    mobileBackupFormatVersion,
			Format:     mobileBackupFormat,
			ExportedAt: now,
			Notes:      notes,
		}
	}
	parseDefault := func(b []byte) (mobileBackupArchive, error) {
		return parseMobileBackupZIPWithLimits(bytes.NewReader(b), int64(len(b)), defaultBackupLimits)
	}

	t.Run("EmptyAndCorrupt", func(t *testing.T) {
		if _, err := parseDefault(nil); err == nil {
			t.Fatal("accepted empty file")
		}
		if _, err := parseDefault([]byte("not a zip archive at all")); err == nil {
			t.Fatal("accepted non-ZIP bytes")
		}
		emptyZip := makeRawZip(t, func(zw *zip.Writer) {})
		if _, err := parseDefault(emptyZip); err == nil {
			t.Fatal("accepted empty ZIP")
		}
	})

	t.Run("ManifestChecks", func(t *testing.T) {
		cases := []struct {
			name string
			data []byte
		}{
			{
				name: "missing manifest",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "notes/fedcba9876543210.txt", []byte("hi"))
				}),
			},
			{
				name: "wrong format",
				data: makeRawZip(t, func(zw *zip.Writer) {
					m := baseManifest()
					m.Format = "some-other-app"
					addZipEntry(t, zw, "manifest.json", validManifestJSON(m))
				}),
			},
			{
				name: "wrong version",
				data: makeRawZip(t, func(zw *zip.Writer) {
					m := baseManifest()
					m.Version = 99
					addZipEntry(t, zw, "manifest.json", validManifestJSON(m))
				}),
			},
			{
				name: "malformed json",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", []byte("{broken"))
				}),
			},
			{
				name: "trailing json",
				data: makeRawZip(t, func(zw *zip.Writer) {
					b := append(validManifestJSON(baseManifest()), []byte(` {"extra":true}`)...)
					addZipEntry(t, zw, "manifest.json", b)
				}),
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := parseDefault(tc.data); err == nil {
					t.Fatalf("%s: expected error", tc.name)
				}
			})
		}
	})

	t.Run("PathAndEntrySecurity", func(t *testing.T) {
		cases := []struct {
			name string
			data []byte
		}{
			{
				name: "path traversal",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					addZipEntry(t, zw, "../evil.txt", []byte("pwn"))
				}),
			},
			{
				name: "nested dotdot",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					addZipEntry(t, zw, "notes/../evil.txt", []byte("pwn"))
				}),
			},
			{
				name: "backslash path",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					addZipEntry(t, zw, `notes\fedcba9876543210.txt`, []byte("pwn"))
				}),
			},
			{
				name: "absolute path",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "/manifest.json", validManifestJSON(baseManifest()))
				}),
			},
			{
				name: "unexpected file",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					addZipEntry(t, zw, "extra.txt", []byte("unexpected"))
				}),
			},
			{
				name: "unexpected directory",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					addZipEntry(t, zw, "other/", nil)
				}),
			},
			{
				name: "symlink entry",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					h := &zip.FileHeader{Name: "notes/fedcba9876543210.txt", Method: zip.Deflate}
					h.SetMode(fs.ModeSymlink | 0o777)
					w, err := zw.CreateHeader(h)
					if err != nil {
						t.Fatal(err)
					}
					_, _ = w.Write([]byte("/etc/passwd"))
				}),
			},
			{
				name: "encrypted flag",
				data: makeRawZip(t, func(zw *zip.Writer) {
					h := &zip.FileHeader{Name: "manifest.json", Method: zip.Deflate, Flags: 0x1}
					w, err := zw.CreateHeader(h)
					if err != nil {
						t.Fatal(err)
					}
					_, _ = w.Write(validManifestJSON(baseManifest()))
				}),
			},
			{
				name: "case colliding duplicate entry",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					addZipEntry(t, zw, "MANIFEST.JSON", validManifestJSON(baseManifest()))
				}),
			},
			{
				name: "unreferenced orphan body",
				data: makeRawZip(t, func(zw *zip.Writer) {
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest()))
					addZipEntry(t, zw, "notes/fedcba9876543210.txt", []byte("orphan"))
				}),
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := parseDefault(tc.data); err == nil {
					t.Fatalf("%s: expected error", tc.name)
				}
			})
		}
	})

	t.Run("RecordValidation", func(t *testing.T) {
		badRecord := func(mutate func(*mobileRecord), body []byte, skipBody bool) []byte {
			rec := baseNote
			mutate(&rec)
			return makeRawZip(t, func(zw *zip.Writer) {
				addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest(rec)))
				if !skipBody {
					addZipEntry(t, zw, "notes/"+rec.Body+".txt", body)
				}
			})
		}

		cases := []struct {
			name string
			data []byte
		}{
			{"invalid ID", badRecord(func(r *mobileRecord) { r.ID = "not-hex" }, []byte("ok"), false)},
			{"invalid Body", badRecord(func(r *mobileRecord) { r.Body = "bad" }, []byte("ok"), true)},
			{"unsupported encoding", badRecord(func(r *mobileRecord) { r.Encoding = "ebcdic" }, []byte("ok"), false)},
			{"unsupported EOL", badRecord(func(r *mobileRecord) { r.EOL = "vt" }, []byte("ok"), false)},
			{"negative scroll", badRecord(func(r *mobileRecord) { r.Scroll = -1 }, []byte("ok"), false)},
			{"too long name", badRecord(func(r *mobileRecord) { r.Name = strings.Repeat("a", backupMaxNameBytes+1) }, []byte("ok"), false)},
			{"missing body file", badRecord(func(r *mobileRecord) {}, nil, true)},
			{"invalid UTF-8 body", badRecord(func(r *mobileRecord) {}, []byte{0xff, 0xfe, 0x00}, false)},
			{
				name: "duplicate case-insensitive IDs",
				data: makeRawZip(t, func(zw *zip.Writer) {
					r1 := baseNote
					r2 := baseNote
					r2.ID = strings.ToUpper(r1.ID)
					r2.Body = "aaaaaaaaaaaaaaaa"
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest(r1, r2)))
					addZipEntry(t, zw, "notes/"+r1.Body+".txt", []byte("one"))
					addZipEntry(t, zw, "notes/"+r2.Body+".txt", []byte("two"))
				}),
			},
			{
				name: "duplicate body IDs",
				data: makeRawZip(t, func(zw *zip.Writer) {
					r1 := baseNote
					r2 := baseNote
					r2.ID = "bbbbbbbbbbbbbbbb"
					addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest(r1, r2)))
					addZipEntry(t, zw, "notes/"+r1.Body+".txt", []byte("one"))
				}),
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := parseDefault(tc.data); err == nil {
					t.Fatalf("%s: expected error", tc.name)
				}
			})
		}
	})

	t.Run("BoundedLimitsAndZipBomb", func(t *testing.T) {
		// Highly compressible payload (simulated zip bomb: tiny compressed bytes, large expanded bytes).
		bombPayload := bytes.Repeat([]byte("A"), 256*1024)
		bombZip := makeRawZip(t, func(zw *zip.Writer) {
			addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest(baseNote)))
			addZipEntry(t, zw, "notes/"+baseNote.Body+".txt", bombPayload)
		})
		if len(bombZip) > 4096 {
			t.Fatalf("expected high compression for bomb test, got %d bytes", len(bombZip))
		}
		limits := defaultBackupLimits
		limits.maxNoteBytes = 64 * 1024
		if _, err := parseMobileBackupZIPWithLimits(bytes.NewReader(bombZip), int64(len(bombZip)), limits); err == nil {
			t.Fatal("accepted single note exceeding maxNoteBytes")
		}

		// Cumulative limit across multiple smaller notes.
		r1 := baseNote
		r2 := baseNote
		r2.ID = "aaaaaaaaaaaaaaaa"
		r2.Body = "bbbbbbbbbbbbbbbb"
		multiZip := makeRawZip(t, func(zw *zip.Writer) {
			addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest(r1, r2)))
			addZipEntry(t, zw, "notes/"+r1.Body+".txt", bytes.Repeat([]byte("x"), 40*1024))
			addZipEntry(t, zw, "notes/"+r2.Body+".txt", bytes.Repeat([]byte("y"), 40*1024))
		})
		limits = defaultBackupLimits
		limits.maxNoteBytes = 64 * 1024
		limits.maxTotalUncompBytes = 64 * 1024
		if _, err := parseMobileBackupZIPWithLimits(bytes.NewReader(multiZip), int64(len(multiZip)), limits); err == nil {
			t.Fatal("accepted archive exceeding cumulative uncompressed limit")
		}

		// Max entries limit.
		limits = defaultBackupLimits
		limits.maxEntries = 1
		if _, err := parseMobileBackupZIPWithLimits(bytes.NewReader(bombZip), int64(len(bombZip)), limits); err == nil {
			t.Fatal("accepted archive exceeding maxEntries")
		}

		// Max notes limit.
		limits = defaultBackupLimits
		limits.maxNotes = 1
		if _, err := parseMobileBackupZIPWithLimits(bytes.NewReader(multiZip), int64(len(multiZip)), limits); err == nil {
			t.Fatal("accepted archive exceeding maxNotes")
		}

		// Max archive size limit.
		limits = defaultBackupLimits
		limits.maxArchiveBytes = 100
		if _, err := parseMobileBackupZIPWithLimits(bytes.NewReader(bombZip), int64(len(bombZip)), limits); err == nil {
			t.Fatal("accepted archive exceeding maxArchiveBytes")
		}

		// Directory path passed to openMobileBackupZIP.
		if _, err := openMobileBackupZIP(t.TempDir()); err == nil {
			t.Fatal("accepted directory instead of regular file")
		}
	})

	t.Run("ClampUTF8AnchorAndHead", func(t *testing.T) {
		rec := baseNote
		rec.Anchor = 2  // mid-rune inside 'ộ' in "Hội"
		rec.Head = 9999 // beyond end of string
		data := makeRawZip(t, func(zw *zip.Writer) {
			addZipEntry(t, zw, "manifest.json", validManifestJSON(baseManifest(rec)))
			addZipEntry(t, zw, "notes/"+rec.Body+".txt", []byte("Hội\r\nAn"))
		})
		archive, err := parseDefault(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := archive.Notes[0]
		if got.Text != "Hội\nAn" {
			t.Fatalf("text not normalized: %q", got.Text)
		}
		if got.Anchor != 1 || got.Head != len(got.Text) {
			t.Fatalf("anchor/head not clamped safely: got (%d, %d), text len %d", got.Anchor, got.Head, len(got.Text))
		}
	})
}

func TestMobileBackupRestoreNonDestructiveFreshIDs(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	source := mobileSample()
	source.notes[0].Trash = true
	source.notes[1].Paper = true
	source.notes[2].Preview = true
	source.notes[2].Encoding = "utf-8-bom"
	source.notes[2].EOL = "crlf"

	var buf bytes.Buffer
	if err := writeMobileBackupZIP(&buf, source.snapshot(), now); err != nil {
		t.Fatal(err)
	}
	archive, err := parseMobileBackupZIPWithLimits(bytes.NewReader(buf.Bytes()), int64(buf.Len()), defaultBackupLimits)
	if err != nil {
		t.Fatal(err)
	}

	// Build destination app with existing note + active draft sharing original IDs!
	dest := newMobileApp()
	existing := &mobileNote{mobileRecord: source.notes[1].mobileRecord}
	existing.Text = "MY LOCAL UNSAVED EDIT"
	dest.notes = []*mobileNote{existing}
	dest.draft = &mobileNote{mobileRecord: mobileRecord{ID: newID(), Body: newID(), Text: "Draft in progress", Encoding: "utf-8", EOL: "lf"}}

	// Restore twice to verify repeated restores never collide and never overwrite.
	firstBatch := buildRestoredMobileNotes(dest.notes, dest.draft, archive, now)
	dest.notes = append(dest.notes, firstBatch...)
	secondBatch := buildRestoredMobileNotes(dest.notes, dest.draft, archive, now)
	dest.notes = append(dest.notes, secondBatch...)

	if dest.notes[0] != existing || existing.Text != "MY LOCAL UNSAVED EDIT" {
		t.Fatal("existing note was overwritten")
	}
	if dest.draft.Text != "Draft in progress" {
		t.Fatal("active draft was modified")
	}
	if len(dest.notes) != 1+2*len(source.notes) {
		t.Fatalf("total notes = %d, want %d", len(dest.notes), 1+2*len(source.notes))
	}

	seenIDs := map[string]bool{}
	seenBodies := map[string]bool{}
	origIDs := map[string]bool{}
	origBodies := map[string]bool{}
	for _, n := range archive.Notes {
		origIDs[n.ID] = true
		origBodies[n.Body] = true
	}

	for i, n := range dest.notes {
		if seenIDs[n.ID] {
			t.Fatalf("duplicate ID at %d: %s", i, n.ID)
		}
		if seenBodies[n.Body] {
			t.Fatalf("duplicate Body at %d: %s", i, n.Body)
		}
		seenIDs[n.ID] = true
		seenBodies[n.Body] = true
		if i > 0 {
			if origIDs[n.ID] || origBodies[n.Body] {
				t.Fatalf("restored note %d reused backup ID/Body", i)
			}
			if n.original != nil {
				t.Fatalf("restored note %d should have nil session original", i)
			}
		}
	}

	// Verify mobileStore round-trip with all restored copies + Trash.
	dir := t.TempDir()
	store := &mobileStore{dir: dir}
	if err := store.save(1, dest.snapshot()); err != nil {
		t.Fatalf("store.save: %v", err)
	}
	loaded, err := (&mobileStore{dir: dir}).load()
	if err != nil {
		t.Fatalf("store.load: %v", err)
	}
	if len(loaded.Notes) != len(dest.notes) {
		t.Fatalf("loaded count = %d, want %d", len(loaded.Notes), len(dest.notes))
	}
	trashCount := 0
	for _, n := range loaded.Notes {
		if n.Trash {
			trashCount++
		}
	}
	if trashCount != 2 {
		t.Fatalf("loaded trash count = %d, want 2", trashCount)
	}
}

func TestMobileBackupUILibraryOnlyAndAccessibility(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 390, 780)

	// Present in Notes library with >= 48x48 touch target.
	r, ok := tt.Find("Backup & Restore")
	if !ok || r.W < 48 || r.H < 48 {
		t.Fatalf("Backup & Restore button missing or too small in library: %v (ok=%v)", r, ok)
	}

	// Absent when viewing a document on phone width.
	click("Groceries")
	if _, ok := tt.Find("Backup & Restore"); ok {
		t.Fatal("Backup & Restore should not be shown inside editor view")
	}

	// Present again on returning to Notes library.
	click("Back to Notes")
	if _, ok := tt.Find("Backup & Restore"); !ok {
		t.Fatal("Backup & Restore did not return with library")
	}

	// Narrow screen + 2x large text scale accessibility check.
	tt.Resize(320, 568)
	tt.SetPreferences(ui.Preferences{TextScale: 2, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	for _, label := range []string{"Backup & Restore", "Trash"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 320 || r.W < 48 || r.H < 48 {
			t.Errorf("%s inaccessible at 320px large type: %v (ok=%v)", label, r, ok)
		}
	}
}

func TestMobileBackupUIExportAndRestoreFlow(t *testing.T) {
	a := mobileSample()
	a.notes[0].Trash = true // include Trash note in library
	dir := t.TempDir()
	a.store = &mobileStore{dir: dir}

	var mu sync.Mutex
	var toasts []string
	tt, click := mobileTest(t, a, 768, 720) // wide tablet: library + editor visible together
	a.toast = func(msg string) {
		mu.Lock()
		toasts = append(toasts, msg)
		mu.Unlock()
	}
	posted := make(chan func(), 16)
	a.post = func(fn func()) { posted <- fn }
	drainOne := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
			tt.Frame()
			tt.Frame()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for posted callback")
		}
	}
	sheet := func(label string) {
		t.Helper()
		click(label)
		tt.Advance(time.Second)
	}

	// Open an existing note on wide layout and type a live edit before exporting.
	click("Groceries")
	drainOne() // open() checkpoint
	openNote := a.active.Peek()
	click("Note text")
	tt.Type("\nFresh basil")
	tt.Frame()

	// 1) Async Export via SaveCopy: verify busy state, temp ZIP contents, and cleanup.
	exportedZipPath := filepath.Join(t.TempDir(), "saved-backup.zip")
	saveGate := make(chan struct{})
	var tempPathDuringSave string
	var suggestedName string
	setTestBackupHooks(a, mobileBackupHooks{
		now: func() time.Time { return time.Date(2026, 12, 14, 15, 4, 5, 0, time.UTC) },
		saveCopy: func(srcPath, name string) (string, error) {
			tempPathDuringSave = srcPath
			suggestedName = name
			<-saveGate
			b, err := os.ReadFile(srcPath)
			if err != nil {
				return "", err
			}
			if err := os.WriteFile(exportedZipPath, b, 0o600); err != nil {
				return "", err
			}
			return exportedZipPath, nil
		},
	})

	sheet("Backup & Restore")
	// Drain the debounced autosave triggered by typing "\nFresh basil" before
	// advancing time for the sheet animation.
	drainOne()
	if !tt.HasText("On this device: 5 notes (4 active, 1 in Trash)") {
		t.Fatalf("unexpected library summary: %q", tt.Texts())
	}
	click("Export backup (.zip)")
	if !a.picker.Peek() || !tt.HasText("Preparing backup…") {
		t.Fatalf("expected busy export state, picker=%v texts=%q", a.picker.Peek(), tt.Texts())
	}
	close(saveGate)
	drainOne()

	if a.picker.Peek() {
		t.Fatal("picker still locked after export")
	}
	if suggestedName != "notepad-backup-2026-12-14-150405.zip" {
		t.Fatalf("suggestedName = %q", suggestedName)
	}
	if _, err := os.Stat(tempPathDuringSave); !os.IsNotExist(err) {
		t.Fatalf("temp export file was not cleaned up: %v", err)
	}
	exportedArchive, err := openMobileBackupZIP(exportedZipPath)
	if err != nil {
		t.Fatalf("exported ZIP invalid: %v", err)
	}
	if exportedArchive.Summary.Total != 5 || exportedArchive.Summary.Trash != 1 {
		t.Fatalf("exported summary = %+v", exportedArchive.Summary)
	}
	foundLiveEdit := false
	for _, n := range exportedArchive.Notes {
		if n.Name == "Groceries" && strings.Contains(n.Text, "Fresh basil") {
			foundLiveEdit = true
		}
	}
	if !foundLiveEdit {
		t.Fatal("exported backup missed live editor text")
	}

	// 2) Export error feedback.
	setTestBackupHooks(a, mobileBackupHooks{
		saveCopy: func(string, string) (string, error) {
			return "", errors.New("storage full")
		},
	})
	tt.Advance(time.Second)
	sheet("Backup & Restore")
	click("Export backup (.zip)")
	drainOne()
	if !tt.HasText("Backup failed: storage full") {
		t.Fatalf("missing export failure feedback: %q", tt.Texts())
	}

	// 3) Corrupt ZIP restore rejected without touching notes.
	badZipPath := filepath.Join(t.TempDir(), "corrupt.zip")
	if err := os.WriteFile(badZipPath, []byte("definitely not zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	setTestBackupHooks(a, mobileBackupHooks{
		openDialog: func(opts mygo.OpenDialogOptions) ([]string, error) {
			if len(opts.Filters) == 0 || len(opts.Filters[0].Extensions) == 0 || opts.Filters[0].Extensions[0] != "zip" {
				return nil, errors.New("missing zip filter")
			}
			return []string{badZipPath}, nil
		},
	})
	beforeCount := len(a.notes)
	click("Restore from backup (.zip)…")
	drainOne()
	if len(a.notes) != beforeCount {
		t.Fatal("corrupt backup mutated notes")
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "Couldn’t read backup:") {
		t.Fatalf("missing corrupt ZIP error: %q", tt.Texts())
	}

	// 4) Valid ZIP -> Preview & Confirm -> Cancel leaves notes unchanged.
	setTestBackupHooks(a, mobileBackupHooks{
		openDialog: func(mygo.OpenDialogOptions) ([]string, error) {
			return []string{exportedZipPath}, nil
		},
	})
	click("Restore from backup (.zip)…")
	drainOne()
	if !tt.HasText("saved-backup.zip") || !tt.HasText("Restore copies") {
		t.Fatalf("preview screen missing expected content: %q", tt.Texts())
	}
	if len(a.notes) != beforeCount {
		t.Fatal("preview mutated notes before confirmation")
	}
	click("Cancel")
	if len(a.notes) != beforeCount || tt.HasText("Restore copies") {
		t.Fatalf("cancel did not return cleanly: count=%d texts=%q", len(a.notes), tt.Texts())
	}

	// 5) Close sheet, make another live edit to openNote, then reopen sheet and confirm restore:
	// verify live edit is preserved and restored copies are persisted.
	sheet("Close sheet")
	click("Note text")
	tt.Type("\nKeep my local edit")
	tt.Frame()
	sheet("Backup & Restore")
	drainOne() // debounced autosave from typing
	click("Restore from backup (.zip)…")
	drainOne()
	click("Restore copies")
	drainOne() // checkpoint save

	if len(a.notes) != beforeCount+5 {
		t.Fatalf("notes count = %d, want %d", len(a.notes), beforeCount+5)
	}
	if a.active.Peek() != openNote || !strings.Contains(openNote.Text, "Keep my local edit") {
		t.Fatalf("restore overwrote active note or local edits: %q", openNote.Text)
	}
	loaded, err := (&mobileStore{dir: dir}).load()
	if err != nil {
		t.Fatalf("store.load: %v", err)
	}
	if len(loaded.Notes) != beforeCount+5 {
		t.Fatalf("persisted count = %d, want %d", len(loaded.Notes), beforeCount+5)
	}
	mu.Lock()
	joinedToasts := strings.Join(toasts, " | ")
	mu.Unlock()
	if !strings.Contains(joinedToasts, "Restored 5 notes (4 active, 1 in Trash)") {
		t.Fatalf("missing restore toast, got: %q", joinedToasts)
	}
}

func TestMobileBackupRestoreSaveFailureAndRetry(t *testing.T) {
	now := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	src := mobileSample()
	src.notes[0].Trash = true
	zipPath := filepath.Join(t.TempDir(), "backup.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMobileBackupZIP(f, src.snapshot(), now); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := newMobileApp()
	a.store = &mobileStore{dir: blocker} // force save failure
	setTestBackupHooks(a, mobileBackupHooks{
		openDialog: func(mygo.OpenDialogOptions) ([]string, error) { return []string{zipPath}, nil },
	})

	var toasts []string
	tt, click := mobileTest(t, a, 390, 780)
	a.toast = func(msg string) { toasts = append(toasts, msg) }
	posted := make(chan func(), 8)
	a.post = func(fn func()) { posted <- fn }
	drainOne := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
			tt.Frame()
			tt.Frame()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for callback")
		}
	}

	click("Backup & Restore")
	tt.Advance(time.Second)
	click("Restore from backup (.zip)…")
	drainOne()
	click("Restore copies")
	drainOne() // first save fails

	if !a.failed.Peek() {
		t.Fatal("expected a.failed = true after save error")
	}
	if a.backup.busy.Peek() != "" {
		t.Fatalf("busy stayed stuck after failure: %q", a.backup.busy.Peek())
	}
	if !strings.Contains(a.backup.errText.Peek(), "couldn’t save on device") {
		t.Fatalf("missing save failure error text: %q", a.backup.errText.Peek())
	}
	for _, msg := range toasts {
		if strings.HasPrefix(msg, "Restored 5 notes") {
			t.Fatalf("falsely reported restore saved despite store error: %q", msg)
		}
	}

	// Retry while storage is STILL broken (a.failed is ALREADY true!):
	// must NOT hang in busy state and must still report failure via a.backupSaved(err).
	click("Retry save on device")
	drainOne()
	if !a.failed.Peek() || a.backup.busy.Peek() != "" {
		t.Fatalf("second failure left bad state: failed=%v busy=%q", a.failed.Peek(), a.backup.busy.Peek())
	}

	// Fix storage directory and click top banner Retry.
	a.store.dir = filepath.Join(dir, "ok-store")
	click("Retry save on device")
	drainOne()

	if a.failed.Peek() {
		t.Fatal("a.failed still true after successful retry")
	}
	if a.backup.pending != nil || a.backup.errText.Peek() != "" {
		t.Fatalf("pending state not cleared: pending=%+v err=%q", a.backup.pending, a.backup.errText.Peek())
	}
	loaded, err := (&mobileStore{dir: a.store.dir}).load()
	if err != nil {
		t.Fatalf("store.load after retry: %v", err)
	}
	if len(loaded.Notes) != 5 {
		t.Fatalf("persisted notes = %d, want 5", len(loaded.Notes))
	}
	if !strings.Contains(strings.Join(toasts, " | "), "Saved restored notes on device") {
		t.Fatalf("missing retry success toast: %q", toasts)
	}
}

func TestMobileBackupCheckpointConcurrentEditRace(t *testing.T) {
	now := time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)
	src := mobileSample()
	zipPath := filepath.Join(t.TempDir(), "backup.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMobileBackupZIP(f, src.snapshot(), now); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	a := mobileSample()
	a.store = &mobileStore{dir: dir}
	setTestBackupHooks(a, mobileBackupHooks{
		openDialog: func(mygo.OpenDialogOptions) ([]string, error) { return []string{zipPath}, nil },
	})

	var toasts []string
	tt, click := mobileTest(t, a, 768, 720)
	a.toast = func(msg string) { toasts = append(toasts, msg) }
	posted := make(chan func(), 16)
	a.post = func(fn func()) { posted <- fn }
	drainOne := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
			tt.Frame()
			tt.Frame()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for callback")
		}
	}

	click("Groceries")
	drainOne() // open checkpoint
	activeNote := a.active.Peek()

	click("Backup & Restore")
	tt.Advance(time.Second)
	click("Restore from backup (.zip)…")
	drainOne()

	// Confirm restore -> triggers checkpoint (seq N) on background goroutine.
	click("Restore copies")
	// Dismiss the sheet and immediately edit the active note BEFORE seq N posts back!
	click("Close sheet")
	tt.Advance(time.Second)
	click("Note text")
	tt.Type("\nConcurrent edit during save")
	tt.Advance(time.Second) // fires debounced checkpoint (seq N+2)

	// Drain seq N (stale) and seq N+2 (latest).
	drainOne()
	drainOne()

	if a.failed.Peek() || a.saved.Peek() != "Saved on device" {
		t.Fatalf("unexpected save state: failed=%v saved=%q", a.failed.Peek(), a.saved.Peek())
	}
	if a.backup.pending != nil || a.backup.busy.Peek() != "" {
		t.Fatalf("restore save did not settle: pending=%+v busy=%q", a.backup.pending, a.backup.busy.Peek())
	}
	if !strings.Contains(activeNote.Text, "Concurrent edit during save") {
		t.Fatal("concurrent edit lost in memory")
	}

	loaded, err := (&mobileStore{dir: dir}).load()
	if err != nil {
		t.Fatalf("store.load: %v", err)
	}
	if len(loaded.Notes) != 10 {
		t.Fatalf("persisted notes = %d, want 10", len(loaded.Notes))
	}
	foundConcurrent := false
	for _, n := range loaded.Notes {
		if n.ID == activeNote.ID && strings.Contains(n.Text, "Concurrent edit during save") {
			foundConcurrent = true
		}
	}
	if !foundConcurrent {
		t.Fatal("concurrent edit lost on disk")
	}
	if !strings.Contains(strings.Join(toasts, " | "), "Restored 5 notes") {
		t.Fatalf("expected restore confirmation toast, got %q", toasts)
	}
}

func TestMobileLibraryOpenActionAndPickerWatch(t *testing.T) {
	a := mobileSample()
	tt, click := mobileTest(t, a, 768, 720)

	// Tablet 280pt sidebar with active note open: Open, Import, and New note must
	// all fit inside [0, 280] with >= 48x48 touch targets.
	click("Groceries")
	for _, label := range []string{"Open", "Import", "New note"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 280 || r.W < 48 || r.H < 48 {
			t.Errorf("%s does not fit in 280pt tablet sidebar: %v (ok=%v)", label, r, ok)
		}
	}

	// Narrow 320px phone at 2x text scale: Open, Import, and New note stay accessible.
	click("Back to Notes")
	tt.Resize(320, 568)
	tt.SetPreferences(ui.Preferences{TextScale: 2, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	for _, label := range []string{"Open", "Import", "New note"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 320 || r.W < 48 || r.H < 48 {
			t.Errorf("%s inaccessible at 320px large type: %v (ok=%v)", label, r, ok)
		}
	}

	// Picker watcher: when a.picker transitions true -> false, a.receive() runs
	// via c.Post(a.receive) and consumes queued external opens.
	a.store = &mobileStore{dir: t.TempDir()}
	a.picker.Set(true)
	tt.Frame()
	a.incoming = []string{filepath.Join(t.TempDir(), "missing.txt")}
	a.picker.Set(false)
	tt.Frame()
	tt.Frame()
	if len(a.incoming) != 0 {
		t.Fatalf("picker false transition did not trigger a.receive(): remaining=%v", a.incoming)
	}
}

func TestMobileBackupSavedNoOpWithoutPending(t *testing.T) {
	a := newMobileApp()
	// Must be a safe no-op with nil controller and with nil pending.
	a.backupSaved(errors.New("disk full"))
	a.backupCtrl()
	a.backupSaved(nil)
	a.backupSaved(errors.New("disk full"))
}

var _ io.ReaderAt = (*bytes.Reader)(nil)
