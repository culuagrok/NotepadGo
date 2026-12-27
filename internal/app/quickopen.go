package app

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

func (w *workspace) filePalette() *command.State {
	p := command.NewState()
	p.Label = "Quick Open"
	files := ui.NewSignalFunc[[]command.Item](nil, nil)
	post := ui.Current().Post
	var cancel context.CancelFunc
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	type scan struct {
		open bool
		root string
	}
	// A folder opened or closed meanwhile lists its files instead.
	ui.Watch(func() scan {
		if !p.Open.Get() {
			return scan{}
		}
		root, _ := w.searchRoot()
		return scan{true, root}
	}, func(v, _ scan) {
		stop()
		if !v.open {
			files.Set(nil)
			return
		}
		root := v.root
		items := w.openTabs()
		files.Set(items)
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		native := w.win != nil
		go func() {
			var recent []string
			if native {
				recent = mygo.App.RecentDocuments()
			}
			results := nearbyFiles(ctx, root, items, recent)
			if ctx.Err() == nil {
				post(func() {
					if ctx.Err() == nil && p.Open.Peek() {
						files.Set(results)
					}
				})
			}
		}()
	})
	// The field reads its hint as the palette opens.
	ui.Watch(func() string { return w.searchHint().quickOpen }, func(hint, _ string) { p.Placeholder = hint })
	command.Palette(p, files, func(id string) {
		if path, ok := strings.CutPrefix(id, "file:"); ok {
			w.open([]string{path})
			return
		}
		for _, other := range w.group().windows {
			for _, n := range other.notes {
				if id == "tab:"+n.id {
					other.choose(n)
					if other != w && other.win != nil {
						other.win.Show()
						other.win.Focus()
					}
					return
				}
			}
		}
	})
	return p
}

func (w *workspace) openTabs() []command.Item {
	var items []command.Item
	for _, other := range w.group().windows {
		for _, n := range other.notes {
			detail := "Open tab"
			if other != w {
				detail = "Other window"
			} else if n == w.active() {
				detail = "Current tab"
			}
			if n.path != "" {
				detail += " · " + n.path
			}
			items = append(items, command.Item{ID: "tab:" + n.id, Title: n.title(), Detail: detail, Keywords: n.path})
		}
	}
	return items
}

// searchHint is what Quick Open and Search All Notes say they look in.
type searchHint struct {
	quickOpen, notes, files string
}

// searchHint follows the folder of the window, as searchRoot does.
func (w *workspace) searchHint() searchHint {
	root, chosen := w.searchRoot()
	switch {
	case !chosen:
		return searchHint{"Search open tabs, recent files and nearby files…", "Search in all open notes and nearby files…",
			"Also search recent files and the current file's folder (Alt+F)"}
	case isVolumeRoot(root):
		return searchHint{"Search open tabs and recent files (not all of " + root + ")…", "Search in all open notes and recent files (not all of " + root + ")…",
			"Also search recent files. " + root + " is a whole drive, too large to search: open a folder in it (Alt+F)"}
	}
	name := folderName(root)
	return searchHint{"Search open tabs, recent files and files in " + name + "…", "Search in all open notes and files in " + name + "…",
		"Also search recent files and the open folder " + root + " (Alt+F)"}
}

// identifyWait is how long files have in all to tell what they are.
const identifyWait = 2 * time.Second

// fileID tells a file from others, whatever path leads to it. It has no info
// for one that is not there.
type fileID struct {
	real string // its path without links
	info fs.FileInfo
}

// identify looks at the files at paths all at once.
func identify(paths []string) []<-chan fileID {
	out := make([]<-chan fileID, len(paths))
	for i, path := range paths {
		ch := make(chan fileID, 1)
		out[i] = ch
		go func() {
			info, err := statEntry(path, true)
			if err != nil {
				ch <- fileID{}
				return
			}
			real, err := realPath(path)
			if err != nil {
				real = path
			}
			ch <- fileID{real, info}
		}()
	}
	return out
}

// Scan filenames only. Never follow symlinks, descend from a volume root,
// or let a large tree keep an abandoned search running.
func nearbyFiles(ctx context.Context, root string, tabs []command.Item, recent []string) []command.Item {
	items := append([]command.Item(nil), tabs...)
	key := func(path string) string {
		if runtime.GOOS == "windows" {
			return strings.ToLower(path)
		}
		return path
	}
	// A file that a tab has by another path, as through a link, is not
	// listed: search would find what is on disk beside what the tab has.
	seen := map[string]bool{}
	// A hard link can have another name, and the file may have grown since
	// the open tabs were identified.
	var open []fs.FileInfo
	inTab := func(info fs.FileInfo) bool {
		return slices.ContainsFunc(open, func(o fs.FileInfo) bool { return os.SameFile(o, info) })
	}
	near := root != "" && !isVolumeRoot(root)
	var tabIDs, recentIDs []<-chan fileID
	if near || len(recent) > 0 {
		var paths []string
		for _, t := range tabs {
			seen[key(t.Keywords)] = true
			if t.Keywords != "" {
				paths = append(paths, t.Keywords)
			}
		}
		tabIDs, recentIDs = identify(paths), identify(recent)
	}
	// A drive that is gone takes long to tell so: its files are known by
	// their paths alone, rather than keep the others waiting.
	wait, cancel := context.WithTimeout(ctx, identifyWait)
	defer cancel()
	answer := func(ch <-chan fileID) (id fileID) {
		select {
		case id = <-ch:
		default:
			select {
			case id = <-ch:
			case <-wait.Done():
			}
		}
		return id
	}
	for _, ch := range tabIDs {
		if id := answer(ch); id.info != nil {
			seen[key(id.real)] = true
			open = append(open, id.info)
		}
	}
	// real is root without the links on the way, when it differs.
	real := ""
	if near {
		if p, err := realPath(root); err == nil && p != root {
			real = p
		}
	}
	add := func(path, detail string) {
		if path == "" || seen[key(path)] {
			return
		}
		if real != "" && within(root, path) {
			if rel, err := filepath.Rel(root, path); err == nil && seen[key(filepath.Join(real, rel))] {
				return
			}
		}
		seen[key(path)] = true
		items = append(items, command.Item{ID: "file:" + path, Title: filepath.Base(path), Detail: detail, Keywords: path})
	}
	for i, path := range recent {
		id := answer(recentIDs[i])
		if ctx.Err() != nil {
			return items
		}
		if id.info != nil {
			if seen[key(id.real)] || inTab(id.info) {
				continue
			}
		}
		add(path, "Recent · "+path)
		if id.info != nil {
			seen[key(id.real)] = true
		}
	}
	if !near || real != "" && isVolumeRoot(real) {
		return items
	}
	// The separator has a root that is itself a link followed.
	root += string(filepath.Separator)
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil || len(items) >= 10000 {
			return fs.SkipAll
		}
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return fs.SkipDir
			}
		} else if d.Type().IsRegular() {
			if len(open) > 0 {
				if info, err := d.Info(); err == nil && inTab(info) {
					return nil
				}
			}
			add(path, path)
		}
		return nil
	})
	return items
}
