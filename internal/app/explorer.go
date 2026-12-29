package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Explorer shows the folder a window has open (File > Open Folder) as a
// tree at its left. The folder is the window's: its tabs come and go, and
// move to other windows, without changing it, and Quick Open and Search All
// Notes look in it whether or not Explorer shows (searchRoot). This file
// keeps the folder and what was read of it; explorer_view.go shows it and
// explorer_files.go makes, renames and trashes entries.

// The width of Explorer at first, and its bounds.
const (
	explorerWidth    = 240
	explorerMinWidth = 160
	explorerMaxWidth = 640
)

// entryKind is what a row of the tree stands for.
type entryKind uint8

const (
	kindDir entryKind = iota
	kindFile
	kindLink // a symlink or junction, shown and never followed
	// The rows below stand in a folder for what it can't list.
	kindLoading
	kindEmpty
	kindFailed
)

// treeItem is a row of the tree. Its path tells it from others of its name;
// a row that is no entry has its folder's, marked (statusKey).
type treeItem struct {
	path, name string
	kind       entryKind
}

// dirState is what a folder held when it was last read.
type dirState struct {
	items  []treeItem
	info   fs.FileInfo // the folder itself then, to tell another in its place
	err    error       // why it could not be read
	loaded bool
	stale  bool   // read it again when it next shows
	seq    uint64 // the read awaited, 0 for none
	cancel context.CancelFunc
}

// stop gives up the read awaited.
func (d *dirState) stop() {
	if d.seq != 0 {
		d.cancel()
		d.seq, d.stale = 0, true
	}
}

// explorer is the folder of a window and its tree. Main thread only; reads
// run on goroutines, which hand their results back with async.
type explorer struct {
	w     *workspace
	root  string // "" for no folder
	shown bool   // the user has Explorer on, whether or not there is room
	width *ui.Signal[float32]

	chosen *ui.Signal[string] // the row the keys are on, by its path
	open   *ui.Set[string]    // the folders expanded
	dirs   map[string]*dirState

	ver     *ui.Signal[uint64] // counts the changes of all above
	scroll  *ui.Signal[uint64] // counts requests to show the row chosen
	gen     uint64             // counts the folders the window had
	seq     uint64             // counts reads
	opening uint64             // counts folders asked for: the last one wins
	giveUp  context.CancelFunc // stops reading the folder asked for
	reveal  string             // the entry to choose once its folder was read
	seeking string             // the file of the tab shown, on the way to its row (follow)
	seekAt  string             // the folder on that way to look in next
	reread  bool               // seekAt was read again, as it didn't list the file
	follows string             // the row chosen for the tab shown last
	asking  bool               // the folder picker shows

	room      bool               // the window is wide enough to show it
	focused   bool               // the tree, or a button of the pane, has the keys
	takeFocus bool               // the tree takes the keys once it shows
	focusTree *ui.Signal[uint64] // counts requests for that

	naming *nameDialog

	read  func(ctx context.Context, dir string, root bool) ([]treeItem, error)
	trash func(path string) error
	// post runs a function on the main thread, once the window shows; until
	// then there is only one goroutine, and work runs at once.
	post  func(func())
	toast func(string)
	mount *byte // the view that shows it
}

// explorer returns the folder of w, made the first time.
func (w *workspace) explorer() *explorer {
	if w.folder == nil {
		w.folder = &explorer{w: w, dirs: map[string]*dirState{}, room: true, width: ui.NewSignal[float32](explorerWidth), chosen: ui.NewSignal(""), open: ui.NewSet[string](),
			ver: ui.NewSignal[uint64](0), scroll: ui.NewSignal[uint64](0), focusTree: ui.NewSignal[uint64](0),
			naming: newNameDialog(), read: readFolder, trash: mygo.Shell.TrashItem}
	}
	return w.folder
}

// async runs work off the main thread, then what it returns on it.
func (x *explorer) async(work func() (done func())) {
	// Not through the view, which may be gone by then: another workspace
	// shows in the window, or this one went to another window.
	post := x.w.later
	if x.w.win == nil {
		if post = x.post; post == nil {
			work()()
			return
		}
	}
	go func() { post(work()) }()
}

func (x *explorer) changed() {
	x.ver.Update(inc)
	x.w.invalidate()
}

// ---- Paths ----

// pathKey is path as the system tells files apart: whatever the case on
// Windows and macOS.
func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		path = strings.ToLower(path)
	}
	return path
}

// within reports whether path is dir or below it.
func within(dir, path string) bool {
	d, p := pathKey(dir), pathKey(path)
	if d == p {
		return true
	}
	if !os.IsPathSeparator(d[len(d)-1]) {
		d += string(filepath.Separator)
	}
	return strings.HasPrefix(p, d)
}

// folderPath is path as a window keeps its folder: absolute, and with the
// separator that ends the root of a network share, as filepath.Dir gives it.
func folderPath(path string) (string, error) {
	p, err := filepath.Abs(path)
	if err == nil && p == filepath.VolumeName(p) {
		p += string(filepath.Separator)
	}
	return p, err
}

// isVolumeRoot reports whether path is a whole drive, share or file system,
// which searches leave out as too large.
func isVolumeRoot(path string) bool { return path != "" && filepath.Dir(path) == path }

// folderName is the name Explorer shows for a folder.
func folderName(path string) string {
	if isVolumeRoot(path) {
		return path
	}
	return filepath.Base(path)
}

// statusMark ends the path of a row that is no entry. No file name has it.
const statusMark = "\x00"

func statusRow(dir, name string, kind entryKind) treeItem {
	return treeItem{path: dir + statusMark, name: name, kind: kind}
}

// parentOf is the folder that shows the row of path.
func parentOf(path string) string {
	if dir, ok := strings.CutSuffix(path, statusMark); ok {
		return dir
	}
	return filepath.Dir(path)
}

// ---- Reading folders ----

var errNotFolder = errors.New("it is not a folder")

// readFolder lists the entries of dir, folders first, by name. Links are
// listed as such: only the folder opened itself may be reached through one.
func readFolder(ctx context.Context, dir string, root bool) ([]treeItem, error) {
	stat := os.Lstat
	if root {
		stat = os.Stat
	}
	info, err := stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errNotFolder
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var items []treeItem
	for {
		// A few at a time: a folder of a slow drive can be given up midway.
		entries, err := f.ReadDir(1024)
		for _, e := range entries {
			kind := kindFile
			switch {
			case isLink(e):
				kind = kindLink
			case e.IsDir():
				kind = kindDir
			}
			items = append(items, treeItem{filepath.Join(dir, e.Name()), e.Name(), kind})
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	sortItems(items)
	return items, nil
}

// sortItems puts folders first, then sorts by name whatever the case, names
// that differ by case alone in the order of their bytes.
func sortItems(items []treeItem) {
	type keyed struct {
		it    treeItem
		lower string
	}
	list := make([]keyed, len(items))
	for i, it := range items {
		list[i] = keyed{it, strings.ToLower(it.name)}
	}
	slices.SortFunc(list, func(a, b keyed) int {
		if ad, bd := a.it.kind == kindDir, b.it.kind == kindDir; ad != bd {
			if ad {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.lower, b.lower); c != 0 {
			return c
		}
		return strings.Compare(a.it.name, b.it.name)
	})
	for i := range list {
		items[i] = list[i].it
	}
}

// load reads dir again. What it held shows until the answer comes.
func (x *explorer) load(dir string) {
	d := x.dirs[dir]
	if d == nil {
		d = &dirState{}
		x.dirs[dir] = d
	}
	d.stop()
	x.seq++
	ctx, cancel := context.WithCancel(context.Background())
	d.seq, d.cancel, d.stale = x.seq, cancel, false
	seq, gen, read, root := x.seq, x.gen, x.read, dir == x.root
	x.changed()
	x.async(func() func() {
		info, _ := statEntry(dir, root) // nil when read fails too
		items, err := read(ctx, dir, root)
		return func() {
			cancel()
			// Another folder, a later read, or a collapse since: too late.
			if x.gen != gen || x.dirs[dir] != d || d.seq != seq {
				return
			}
			d.info = info
			x.loaded(dir, d, items, err)
		}
	})
}

// loaded takes what a read of dir gave.
func (x *explorer) loaded(dir string, d *dirState, items []treeItem, err error) {
	old := d.items
	d.seq, d.items, d.err, d.loaded = 0, items, err, err == nil
	if err == nil {
		// Folders that are gone take what was read of them along.
		// One whose name changed only its case stays expanded.
		dirs, now := map[string]bool{}, map[string]string{}
		for _, it := range items {
			if it.kind == kindDir {
				dirs[it.path] = true
				now[pathKey(it.path)] = it.path
			}
		}
		for _, it := range old {
			if it.kind != kindDir || dirs[it.path] {
				continue
			}
			if to := now[pathKey(it.path)]; to != "" {
				x.moved(it.path, to)
			} else {
				x.forget(it.path)
			}
		}
	}
	x.settle(dir, old)
	x.changed()
	x.sync()
	x.seek()
}

// forget drops what was read of path and below it, collapsed.
func (x *explorer) forget(path string) {
	for p, d := range x.dirs {
		if p != x.root && within(path, p) {
			d.stop()
			delete(x.dirs, p)
		}
	}
	for _, p := range x.open.PeekKeys() {
		if within(path, p) {
			x.open.Delete(p)
		}
	}
}

// sync reads the folders that show and were not read, or not since they
// last showed, and gives up reads of those that no longer show.
func (x *explorer) sync() {
	if x.root == "" || !x.shown || x.w.sticky || x.w.closed {
		return
	}
	if x.w.win != nil && x.mount == nil {
		return // no window shows it: the view reads what is due once made
	}
	live := map[string]bool{}
	var walk func(dir string)
	walk = func(dir string) {
		live[dir] = true
		if d := x.dirs[dir]; d != nil {
			for _, it := range d.items {
				if it.kind == kindDir && x.open.PeekHas(it.path) {
					walk(it.path)
				}
			}
		}
	}
	walk(x.root)
	for dir, d := range x.dirs {
		if !live[dir] {
			d.stop()
			d.stale = true
		}
	}
	var due []string
	for dir := range live {
		d := x.dirs[dir]
		if d == nil {
			d = &dirState{stale: true}
			x.dirs[dir] = d
		}
		if d.stale {
			due = append(due, dir)
		}
	}
	for _, dir := range due {
		// Reading one folder can tell that another is gone.
		if d := x.dirs[dir]; d != nil && d.stale {
			x.load(dir)
		}
	}
}

// refresh reads every folder that shows again.
func (x *explorer) refresh() {
	for _, d := range x.dirs {
		d.stop()
		d.stale = true
	}
	x.sync()
}

// stop gives up every read, and opening the folder asked for.
func (x *explorer) stop() {
	x.supersede()
	x.stopReads()
}

// stopReads gives up every read, to be made again when the folder next shows.
func (x *explorer) stopReads() {
	for _, d := range x.dirs {
		d.stop()
	}
}

// supersede gives up opening the folder asked for before.
func (x *explorer) supersede() {
	x.opening++
	if x.giveUp != nil {
		x.giveUp()
		x.giveUp = nil
	}
}

// ---- Rows ----

// closedKids are the children of a folder that is collapsed: some, unknown.
var closedKids = []treeItem{}

// childRows are the rows inside dir, open: its entries, or one row that
// tells why it has none.
func (x *explorer) childRows(dir string) []treeItem {
	d := x.dirs[dir]
	switch {
	case d != nil && d.loaded && len(d.items) > 0:
		return d.items
	case d != nil && d.loaded:
		return []treeItem{statusRow(dir, "Empty folder", kindEmpty)}
	case d != nil && d.err != nil && d.seq == 0:
		return []treeItem{statusRow(dir, plainError(d.err), kindFailed)}
	}
	return []treeItem{statusRow(dir, "Loading…", kindLoading)}
}

// kids are the rows inside it, nil when it holds none.
func (x *explorer) kids(it treeItem) []treeItem {
	switch {
	case it.kind != kindDir:
		return nil
	case !x.open.PeekHas(it.path):
		return closedKids
	}
	return x.childRows(it.path)
}

// rows are the rows that show, from the top.
func (x *explorer) rows() []treeItem {
	var out []treeItem
	var walk func(items []treeItem)
	walk = func(items []treeItem) {
		for _, it := range items {
			out = append(out, it)
			walk(x.kids(it))
		}
	}
	if x.root != "" {
		walk(x.childRows(x.root))
	}
	return out
}

// showsRow reports whether the row of path is among those that show.
func (x *explorer) showsRow(path string) bool {
	for path != x.root {
		dir := parentOf(path)
		if dir == path || dir != x.root && !x.open.PeekHas(dir) ||
			!slices.ContainsFunc(x.childRows(dir), func(it treeItem) bool { return it.path == path }) {
			return false
		}
		path = dir
	}
	return true
}

// settle moves the choice off a row that went as dir, which held old, was
// read again: to the folder nearest around it, or else to the row that took
// its place. An entry just made is chosen instead.
func (x *explorer) settle(dir string, old []treeItem) {
	if x.reveal != "" && parentOf(x.reveal) == dir {
		path := x.reveal
		x.reveal = ""
		if x.showsRow(path) {
			x.chosen.Set(path)
			x.scroll.Update(inc)
			return
		}
	}
	cur := x.chosen.Peek()
	if cur == "" || x.showsRow(cur) {
		return
	}
	top := cur
	for p := parentOf(cur); p != x.root; p = parentOf(p) {
		if parentOf(p) == p {
			break
		}
		if x.showsRow(p) {
			x.chosen.Set(p)
			return
		}
		top = p
	}
	next := ""
	if rows := x.childRows(x.root); dir == x.root {
		at := slices.IndexFunc(old, func(it treeItem) bool { return it.path == top })
		next = rows[min(max(at, 0), len(rows)-1)].path
	}
	x.chosen.Set(next)
}

// ---- The file of the tab shown ----

// follow chooses the row of the file at path, that of the tab shown, and
// scrolls to it, expanding the folders around it. A file elsewhere, or "" for
// a tab without one, has no row: the one of the tab before is left.
func (x *explorer) follow(path string) {
	x.seeking, x.seekAt, x.reread = path, x.root, false
	if x.root == "" || path == "" || !within(x.root, path) {
		x.unfollow()
		return
	}
	x.seek()
}

// unfollow gives up the file sought and takes the choice off the one before.
func (x *explorer) unfollow() {
	x.seeking = ""
	if x.follows != "" && x.chosen.Peek() == x.follows {
		x.chosen.Set("")
	}
	x.follows = ""
}

// seek goes on to the row of the file sought, as far as the folders on the
// way were read; loaded calls it again for the rest.
func (x *explorer) seek() {
	for x.seeking != "" {
		dir := x.seekAt
		if dir != x.root && (!x.open.PeekHas(dir) || !x.showsRow(dir)) {
			x.unfollow() // collapsed since, or gone
			return
		}
		d := x.dirs[dir]
		if d == nil || !d.loaded {
			if d != nil && d.err != nil && d.seq == 0 && !d.stale {
				x.unfollow()
			}
			return
		}
		name := strings.TrimPrefix(pathKey(x.seeking)[len(pathKey(dir)):], string(filepath.Separator))
		name, _, inside := strings.Cut(name, string(filepath.Separator))
		i := slices.IndexFunc(d.items, func(it treeItem) bool {
			return (it.kind == kindDir) == inside && pathKey(it.name) == name
		})
		switch {
		case i < 0 && (d.seq != 0 || d.stale):
			return // it is being read again
		case i < 0 && !x.reread:
			// Made since, as by Save As or another program.
			x.reread = true
			x.load(dir)
			return
		case i < 0:
			x.unfollow()
			return
		case !inside:
			x.seeking, x.follows = "", d.items[i].path
			x.chosen.Set(x.follows)
			x.scroll.Update(inc)
			return
		}
		x.seekAt, x.reread = d.items[i].path, false
		x.open.Add(x.seekAt)
		x.sync()
	}
}

// ---- Opening, hiding and closing ----

// askFolder asks which folder to open, "" for none. It runs on a goroutine;
// tests replace it.
var askFolder = func(w *workspace) (string, error) {
	paths, err := openPicker(mygo.OpenDialogOptions{Parent: w.win, Title: "Open Folder", Directory: true, CreateDirectories: true})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// openFolderDialog asks which folder to open, and opens it.
func (w *workspace) openFolderDialog() {
	x := w.explorer()
	if w.sticky || x.asking {
		return
	}
	x.asking = true
	x.async(func() func() {
		path, err := askFolder(w)
		return func() {
			x.asking = false
			w.syncFolderMenus() // choosing View > Explorer checked it
			switch {
			case err != nil:
				w.showError("The folder could not be chosen.", err)
			case path != "":
				x.openFolder(path, "")
			}
		}
	})
}

const (
	folderAutomatic = "automatic"
	folderNew       = "new window"
	folderCurrent   = "current window"
)

func (x *explorer) rootMatches(info fs.FileInfo) bool {
	d := x.dirs[x.root]
	return d != nil && d.info != nil && info != nil && os.SameFile(d.info, info)
}

// unreadRoots are the explorers whose folder was not read yet, as of a
// workspace not shown since the launch, by the paths of their folders.
func (g *group) unreadRoots() (list []*explorer, paths []string) {
	for _, o := range g.windows {
		if x := o.folder; x != nil && x.root != "" {
			if d := x.dirs[x.root]; d == nil || d.info == nil {
				list, paths = append(list, x), append(paths, x.root)
			}
		}
	}
	return list, paths
}

// identifyRoots tells what the folders at paths are, nil for those that
// don't answer in time. It runs off the main thread.
func identifyRoots(paths []string) []fs.FileInfo {
	infos := make([]fs.FileInfo, len(paths))
	if len(paths) == 0 {
		return infos
	}
	late := time.After(identifyWait)
	for i, ch := range identify(paths) {
		select {
		case id := <-ch:
			infos[i] = id.info
		case <-late:
			return infos
		}
	}
	return infos
}

// folderWindow is the workspace the folder root, which is info, opens in:
// the one that has it, or as Files > Open folders in says. Automatic takes w
// while it holds nothing, else a new workspace of its window.
//
// Choose after the read succeeds. The user might have started typing or
// another window might have opened this folder while the read was pending.
func (w *workspace) folderWindow(root string, info fs.FileInfo) *workspace {
	g := w.group()
	for _, o := range g.windows {
		x := o.folder
		if o.closed || o.sticky || x == nil || x.root == "" {
			continue
		}
		if x.root == root || x.rootMatches(info) {
			return o
		}
	}
	if g.openFoldersIn == folderCurrent {
		return w
	}
	if g.openFoldersIn != folderNew && w.blank() {
		return w
	}
	if g.openFoldersIn == folderNew {
		return w.blankWindow()
	}
	return w.newSpace()
}

// homeOf is the workspace the file at path opens in when asked for from w: w
// when its folder holds the file, else the one whose folder does, the
// innermost when several do, one in the window of w before others. It is w
// when none does.
func (w *workspace) homeOf(path string) *workspace {
	holds := func(o *workspace) bool {
		return !o.closed && !o.sticky && o.folder != nil && o.folder.root != "" && within(o.folder.root, path)
	}
	if w.sticky || holds(w) {
		return w
	}
	home := w
	for _, o := range w.group().windows {
		if !holds(o) {
			continue
		}
		if home != w {
			// Both hold path, so the longer folder is inside the other.
			d := len(pathKey(o.folder.root)) - len(pathKey(home.folder.root))
			if d < 0 || d == 0 && (home.frame == w.frame || o.frame != w.frame) {
				continue
			}
		}
		home = o
	}
	return home
}

// openFolder validates the folder before choosing a window. Files dropped
// with it go to the same window, or to the original one if the folder fails.
func (x *explorer) openFolder(path, note string, files ...string) {
	w := x.w
	if w.sticky || w.closed {
		return
	}
	x.supersede()
	turn, read := x.opening, x.read
	g := w.group()
	ctx, cancel := context.WithCancel(context.Background())
	x.giveUp = cancel
	unread, roots := g.unreadRoots()
	x.async(func() func() {
		before := g.claims.version()
		root, err := folderPath(path)
		var items []treeItem
		var info fs.FileInfo
		if err == nil {
			info, _ = statEntry(root, true)
			items, err = read(ctx, root, true)
		}
		var infos []fs.FileInfo
		if err == nil {
			infos = identifyRoots(roots)
		}
		return func() {
			cancel()
			if turn != x.opening {
				return
			}
			x.giveUp = nil
			if w.sticky || w.closed {
				return
			}
			if err != nil {
				tellUser(w, "“"+folderName(root)+"” could not be opened.", root+"\n\n"+plainError(err))
				if len(files) > 0 {
					w.open(files)
				}
				return
			}
			if g.retryRead(root, before, func() {
				w.later(func() {
					if turn == x.opening { // no other was asked for since
						x.openFolder(path, note, files...)
					}
				})
			}) {
				return
			}
			for i, o := range unread {
				if infos[i] == nil || o.root != roots[i] {
					continue
				}
				if o.dirs[o.root] == nil {
					o.dirs[o.root] = &dirState{stale: true}
				}
				if d := o.dirs[o.root]; d.info == nil {
					d.info = infos[i]
				}
			}
			toast := x.toast // lost once dst shows in place of w
			dst := w.folderWindow(root, info)
			tree := dst.explorer()
			if dst != w && tree.root != "" {
				if dst.win != nil && dst.win.IsMinimized() {
					dst.win.Restore()
				}
				dst.show()
			}
			if tree.root != "" && tree.root != root && tree.rootMatches(info) {
				// A different path to the same directory. Keep the original
				// spelling so expanded rows and selections retain their keys.
				if !tree.shown {
					dst.toggleExplorer()
				}
				tree.refresh()
				tree.wantFocus()
			} else {
				tree.setRoot(root, items, info)
			}
			if dst.frame != w.frame {
				toast = tree.toast
			}
			if note != "" && toast != nil {
				toast(note)
			}
			if len(files) > 0 {
				dst.open(files)
			}
		}
	})
}

// setRoot makes root, which is info and holds items, the folder of the window.
func (x *explorer) setRoot(root string, items []treeItem, info fs.FileInfo) {
	if x.root != root {
		x.clear()
		x.root = root
	}
	x.shown = true
	d := x.dirs[root]
	if d == nil {
		d = &dirState{}
		x.dirs[root] = d
	}
	d.stop()
	d.stale, d.info = false, info
	x.loaded(root, d, items, nil)
	x.wantFocus()
	x.rootChanged()
}

// clear forgets the folder and all that was read of it.
func (x *explorer) clear() {
	x.stop()
	x.gen++
	x.root, x.reveal, x.seeking, x.follows = "", "", "", ""
	x.dirs = map[string]*dirState{}
	x.open.Clear()
	x.chosen.Set("")
	x.naming.close()
}

// closeFolder closes the folder of the window; its tabs stay.
func (w *workspace) closeFolder() {
	x := w.explorer()
	if w.sticky || x.root == "" {
		return
	}
	x.clear()
	x.shown = false
	x.leave()
	x.rootChanged()
}

// toggleExplorer shows Explorer or hides it; with no folder yet, it asks
// for one.
func (w *workspace) toggleExplorer() {
	x := w.explorer()
	switch {
	case w.sticky:
	case x.root == "":
		w.openFolderDialog()
	default:
		x.shown = !x.shown
		// A menu's click batches nothing: the pane shows before it takes
		// the keys.
		x.changed()
		if x.shown {
			x.sync()
			x.wantFocus()
			if !x.room && x.toast != nil {
				x.toast("Make the window wider to see Explorer.")
			}
		} else {
			x.leave()
		}
		w.touch()
	}
	w.syncFolderMenus()
}

// rootChanged tells what follows the folder of the window.
func (x *explorer) rootChanged() {
	x.changed()
	x.w.syncFolderMenus()
	x.w.touch()
}

// wantFocus gives the tree the keyboard, once it shows.
func (x *explorer) wantFocus() {
	x.takeFocus = true
	x.focusTree.Update(inc)
}

// leave gives the editor the keyboard back when Explorer has it.
func (x *explorer) leave() {
	x.takeFocus = false
	if x.focused {
		x.w.focusEditor()
	}
}

// focusEditor gives the editor of the tab shown the keyboard.
func (w *workspace) focusEditor() {
	w.editorFocus.Update(inc)
	w.invalidate()
}

// syncFolderMenus checks and enables the menu items of the folder of w, when
// its window is the one the menu bar acts on.
func (w *workspace) syncFolderMenus() {
	if menu == nil || w.group().target() != w {
		return
	}
	w.checkFolderMenus()
}

func (w *workspace) checkFolderMenus() {
	x := w.explorer()
	enable("open-folder", !w.sticky)
	enable("close-folder", !w.sticky && x.root != "")
	enable("explorer", !w.sticky)
	check("explorer", !w.sticky && x.root != "" && x.shown)
}

// droppedFolders are the folders among the paths dropped on a window.
func droppedFolders(paths []string) []string {
	var dirs []string
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			dirs = append(dirs, p)
		}
	}
	return dirs
}

// ---- The session ----

// keep writes the folder of the window into sw, and nothing read of it.
func (x *explorer) keep(sw *sessionWindow) {
	sw.Folder, sw.Explorer = x.root, x.root != "" && x.shown
	if v := x.width.Peek(); v != explorerWidth {
		sw.ExplorerWidth = v
	}
}

// restore takes the folder of the window from sw. It is read once the
// window shows: a drive that is gone keeps no tab waiting.
func (x *explorer) restore(sw sessionWindow) {
	if v := sw.ExplorerWidth; v > 0 {
		x.width.Set(min(max(v, explorerMinWidth), explorerMaxWidth))
	}
	if filepath.IsAbs(sw.Folder) {
		if root, err := folderPath(sw.Folder); err == nil {
			x.root, x.shown = root, sw.Explorer
		}
	}
}

// ---- Where searches look ----

// searchRoot is the folder Quick Open and Search All Notes look in besides
// what is open: the window's, or else the one of the file shown, or "".
// chosen tells that it is the window's. Bindings calling it follow the
// window's folder, not the tab shown.
func (w *workspace) searchRoot() (dir string, chosen bool) {
	x := w.explorer()
	x.ver.Get()
	if x.root != "" && !w.sticky {
		return x.root, true
	}
	if n := w.active(); n != nil && n.path != "" {
		return filepath.Dir(n.path), false
	}
	return "", false
}

// plainError is what went wrong with a file, without the call and the path
// the interface shows already.
func plainError(err error) string {
	var pe *os.PathError
	var le *os.LinkError
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "It is not there any more."
	case errors.Is(err, os.ErrPermission):
		return "You don't have permission."
	case errors.As(err, &pe):
		err = pe.Err
	case errors.As(err, &le):
		err = le.Err
	}
	text := err.Error()
	if r := []rune(text); len(r) > 0 {
		text = strings.ToUpper(string(r[:1])) + string(r[1:])
	}
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}
