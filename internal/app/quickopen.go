package app

import (
	"context"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

func (w *workspace) filePalette() *command.State {
	p := command.NewState()
	p.Label = "Quick Open"
	p.Placeholder = "Search open tabs, recent files and nearby files…"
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
	ui.Watch(p.Open.Get, func(open, _ bool) {
		stop()
		if !open {
			files.Set(nil)
			return
		}
		items := w.openTabs()
		files.Set(items)
		var root string
		if n := w.active(); n != nil && n.path != "" {
			root = filepath.Dir(n.path)
		}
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
	seen := map[string]bool{}
	for _, t := range tabs {
		seen[key(t.Keywords)] = true
	}
	add := func(path, detail string) {
		if path == "" || seen[key(path)] {
			return
		}
		seen[key(path)] = true
		items = append(items, command.Item{ID: "file:" + path, Title: filepath.Base(path), Detail: detail, Keywords: path})
	}
	for _, path := range recent {
		add(path, "Recent · "+path)
	}
	if root == "" || filepath.Dir(root) == root {
		return items
	}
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
			add(path, path)
		}
		return nil
	})
	return items
}
