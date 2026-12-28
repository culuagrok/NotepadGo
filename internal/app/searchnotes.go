package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/command"

	"notepad/internal/textfile"
)

// Search All Notes looks for text in what every window has open, unsaved
// notes included, and in the files Quick Open lists: recent ones and those
// in the open folder, or near the file shown. This file finds the matches, off the main thread;
// searchnotes_view.go shows them.

const (
	searchDocHits    = 200       // matches listed per document
	searchMaxHits    = 2000      // matches listed in all
	searchFileSize   = 4 << 20   // larger files are left out
	searchTotalBytes = 256 << 20 // read from files per search
	searchChunk      = 1 << 20   // looked in at once, before asking whether to go on
	searchFileDelay  = 250 * time.Millisecond
)

// searchQuery is what to look for, and how.
type searchQuery struct {
	text                   string
	regex, matchCase, word bool
	files                  bool // look in files too, not only in open tabs
}

// compile returns the expression q looks for. Whole words are checked on
// each match, as \b knows only ASCII letters.
func (q searchQuery) compile() (*regexp.Regexp, error) {
	expr := q.text
	if !q.regex {
		expr = regexp.QuoteMeta(expr)
	}
	flags := "(?m)"
	if !q.matchCase {
		flags = "(?mi)"
	}
	// Compiled alone first, so that an error is about what was typed.
	if _, err := regexp.Compile(expr); err != nil {
		return nil, err
	}
	return regexp.Compile(flags + expr)
}

// searchDoc is a document to look in: the text of a tab, or a file, whose
// text is read when its turn comes.
type searchDoc struct {
	tab           string // the id of the tab's note, "" for a file
	path          string // the file's, "" for an untitled note
	title, detail string
	text          string
}

func (d searchDoc) key() string {
	if d.tab != "" {
		return "tab:" + d.tab
	}
	return "file:" + d.path
}

// searchRow is a row of the results: a document's heading, or a match.
type searchRow struct {
	id     string
	header bool
	doc    searchDoc // without its text
	count  int       // of a heading: the matches listed under it
	more   bool      // of a heading: the document has more than those

	start, end int    // byte offsets of the match in the document
	match      string // the text matched
	line       int    // the line it starts on, from 0
	snippet    string // the line, cut around the match
	from, to   int    // the match in snippet
}

// searchResult is what a search found so far.
type searchResult struct {
	rows       []searchRow
	hits, docs int
	limited    bool // there are more matches than listed, or files not reached
	skipped    int  // files too large or online only
}

// add looks for q, compiled as re, in text and lists its matches under a
// heading for d. What it lists is worth nothing once ctx ends.
func (r *searchResult) add(ctx context.Context, d searchDoc, text string, q searchQuery, re *regexp.Regexp) {
	room := min(searchDocHits, searchMaxHits-r.hits)
	if room <= 0 {
		r.limited = true
		return
	}
	d.text = ""
	head := len(r.rows)
	line, counted := 0, 0 // the newlines before counted
	n, more := 0, false
	eachMatch(ctx, text, re, !q.regex, func(start, end int) bool {
		if start == end || q.word && !wholeWord(text, start, end) {
			return true
		}
		if n == room {
			more = true
			return false
		}
		if n == 0 {
			r.rows = append(r.rows, searchRow{id: d.key(), header: true, doc: d})
		}
		n++
		line += strings.Count(text[counted:start], "\n")
		counted = start
		row := searchRow{id: fmt.Sprintf("%s:%d", d.key(), start), doc: d, start: start, end: end, line: line}
		// Copies, so that a match doesn't keep its whole file in memory.
		row.match = strings.Clone(text[start:end])
		row.snippet, row.from, row.to = snippetOf(text, start, end)
		r.rows = append(r.rows, row)
		return true
	})
	if n == 0 {
		return
	}
	r.rows[head].count, r.rows[head].more = n, more
	r.hits += n
	r.docs++
	r.limited = r.limited || more
}

// eachMatch calls fn with the matches of re in text, in order, until it
// returns false or ctx ends. A search can't be stopped midway, so when
// lines says that no match crosses a line, it goes a chunk at a time.
func eachMatch(ctx context.Context, text string, re *regexp.Regexp, lines bool, fn func(start, end int) bool) {
	for base := 0; base < len(text); {
		stop := len(text)
		if lines && stop-base > searchChunk {
			if i := strings.IndexByte(text[base+searchChunk:], '\n'); i >= 0 {
				stop = base + searchChunk + i + 1
			}
		}
		// Few matches are needed of most documents: more are asked for only
		// when the first ones were not enough.
		for limit, seen := 2*searchDocHits, 0; ; limit *= 4 {
			if ctx.Err() != nil {
				return
			}
			found := re.FindAllStringIndex(text[base:stop], limit)
			for _, m := range found[seen:] {
				if !fn(base+m[0], base+m[1]) {
					return
				}
			}
			if seen = len(found); seen < limit {
				break
			}
		}
		base = stop
	}
}

// wholeWord reports whether no letter, digit or underscore touches the
// match from start to end, in any script.
func wholeWord(text string, start, end int) bool {
	part := func(r rune) bool {
		return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
	}
	before, _ := utf8.DecodeLastRuneInString(text[:start])
	after, _ := utf8.DecodeRuneInString(text[end:])
	return (start == 0 || !part(before)) && (end == len(text) || !part(after))
}

// The runes of a line a snippet shows before a match and in all.
const (
	snippetBefore = 36
	snippetRunes  = 200
)

// snippetOf returns the line of the match from start to end, without its
// indentation and cut around the match, and where the match is in it. Of
// a match over several lines, it has the first.
func snippetOf(text string, start, end int) (snippet string, from, to int) {
	// Only what can show is looked at: a line may be megabytes long.
	a := max(0, start-(snippetBefore+1)*utf8.UTFMax)
	a += strings.LastIndexByte(text[a:start], '\n') + 1
	b := min(len(text), start+(snippetRunes+1)*utf8.UTFMax)
	if i := strings.IndexByte(text[start:b], '\n'); i >= 0 {
		b = start + i
	}
	end = min(end, b)
	for a < start && (text[a] == ' ' || text[a] == '\t') {
		a++
	}
	pre := ""
	at := start
	for i := 0; i < snippetBefore && at > a; i++ {
		_, size := utf8.DecodeLastRuneInString(text[a:at])
		at -= size
	}
	if at > a {
		pre = "…"
	}
	stop := at
	for i := 0; i < snippetRunes && stop < b; i++ {
		_, size := utf8.DecodeRuneInString(text[stop:b])
		stop += size
	}
	end = min(end, stop)
	post := ""
	if stop < b {
		post = "…"
	}
	// A tab is one byte, as the space shown for it.
	line := strings.ReplaceAll(strings.Clone(text[at:stop]), "\t", " ")
	return pre + line + post, len(pre) + start - at, len(pre) + end - at
}

// searchTabs returns the open documents, the tab shown first, then those
// of its window, then those of the others. Main thread only.
func (w *workspace) searchTabs() []searchDoc {
	var docs []searchDoc
	add := func(o *workspace, n *note) {
		detail := ""
		switch {
		case n == w.active():
			detail = "Current tab"
		case o != w && o.sticky:
			detail = "Sticky note"
		case o != w:
			detail = o.whereabouts(w)
		}
		if n.path != "" {
			if detail != "" {
				detail += " · "
			}
			detail += n.path
		} else if detail == "" {
			detail = "Not saved"
		}
		docs = append(docs, searchDoc{tab: n.id, path: n.path, title: n.title(), detail: detail, text: n.text()})
	}
	if n := w.active(); n != nil {
		add(w, n)
	}
	for _, n := range w.notes {
		if n != w.active() {
			add(w, n)
		}
	}
	for _, o := range w.group().windows {
		if o != w {
			for _, n := range o.notes {
				add(o, n)
			}
		}
	}
	return docs
}

// nearbyDocs returns the files Quick Open lists that no tab has, those in
// root first: recent files may be on a network drive that is gone, which
// takes long to tell.
func nearbyDocs(ctx context.Context, root string, tabs []searchDoc, recent []string) []searchDoc {
	items := make([]command.Item, len(tabs))
	for i, d := range tabs {
		items[i] = command.Item{ID: "tab:" + d.tab, Keywords: d.path}
	}
	var docs, others []searchDoc
	for _, it := range nearbyFiles(ctx, root, items, recent)[len(items):] {
		path := it.Keywords
		detail, near := path, false
		if root != "" {
			if rel, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(rel, "..") {
				if detail, near = rel, true; rel == filepath.Base(path) {
					detail = "In this folder"
				}
			}
		}
		d := searchDoc{path: path, title: filepath.Base(path), detail: detail}
		if near {
			docs = append(docs, d)
		} else {
			others = append(others, d)
		}
	}
	return append(docs, others...)
}

// readForSearch returns the text of the file at path, as a tab would show
// it, and how many bytes it read. ok is false for one that can't be read or
// is not text; skipped tells that it was left out as too large, or because
// reading would download it, as OneDrive's online-only files.
func readForSearch(path string) (text string, size int64, ok, skipped bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", 0, false, false
	}
	if info.Size() > searchFileSize || onlineOnly(info) {
		return "", 0, false, true
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", 0, false, false
	}
	size = int64(len(b))
	id := textfile.DetectEncoding(b)
	if !strings.HasPrefix(id, "utf-16") && bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
		return "", size, false, false
	}
	f, err := textfile.DecodeAs(b, id)
	return f.Text, size, err == nil, false
}

// runSearch looks for q in tabs, then, a moment later, in the files that
// files lists. It calls show with what it found so far, last with done
// true, unless ctx ends first. It runs on a goroutine.
func runSearch(ctx context.Context, q searchQuery, re *regexp.Regexp, tabs []searchDoc, files func() []searchDoc, show func(r searchResult, done bool)) {
	var r searchResult
	publish := func(done bool) {
		if ctx.Err() == nil {
			out := r
			out.rows = slices.Clone(r.rows)
			show(out, done)
		}
	}
	for _, d := range tabs {
		if ctx.Err() != nil {
			return
		}
		r.add(ctx, d, d.text, q, re)
	}
	// One letter would match in nearly every file.
	if !q.files || utf8.RuneCountInString(q.text) < 2 {
		publish(true)
		return
	}
	publish(false)
	select {
	case <-ctx.Done():
		return
	case <-time.After(searchFileDelay): // the next key may come
	}
	read, last := int64(0), time.Now()
	for _, d := range files() {
		if ctx.Err() != nil {
			return
		}
		if r.hits >= searchMaxHits || read >= searchTotalBytes {
			r.limited = true
			break
		}
		text, size, ok, skipped := readForSearch(d.path)
		read += size
		if skipped {
			r.skipped++
		}
		if !ok {
			continue
		}
		before := r.hits
		r.add(ctx, d, text, q, re)
		if r.hits > before && time.Since(last) > 200*time.Millisecond {
			publish(false)
			last = time.Now()
		}
	}
	publish(true)
}
