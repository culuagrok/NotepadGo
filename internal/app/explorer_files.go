package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What Explorer does to files: it makes, renames and trashes entries. It
// never replaces an entry, never deletes one for good, and leaves alone what
// a tab or a window has open.

// ---- Names ----

// checkName tells what is wrong with name as that of one new entry, on the
// system goos.
func checkName(name, goos string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("Enter a name.")
	case name == "." || name == "..":
		return fmt.Errorf("“%s” is not a name.", name)
	case strings.ContainsAny(name, "/\\"):
		return errors.New("A name can't contain / or \\.")
	case strings.ContainsFunc(name, unicode.IsControl):
		return errors.New("A name can't contain control characters.")
	case goos == "darwin" && strings.Contains(name, ":"):
		return errors.New("A name can't contain a colon.")
	case goos != "windows":
		return nil
	case strings.ContainsAny(name, `<>:"|?*`):
		return errors.New(`A name can't contain any of < > : " | ? *`)
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return errors.New("A name can't end with a period or a space.")
	case reservedName(name):
		return fmt.Errorf("Windows keeps the name “%s” for itself.", name)
	}
	return nil
}

// reservedName reports whether Windows takes name for a device, whatever its
// extension.
func reservedName(name string) bool {
	base, _, _ := strings.Cut(name, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	for _, port := range []string{"COM", "LPT"} {
		if n, ok := strings.CutPrefix(base, port); ok && len([]rune(n)) == 1 && strings.Contains("123456789¹²³", n) {
			return true
		}
	}
	return false
}

// ---- The file system ----

var (
	errNoSafeRename = errors.New("this drive can't rename without the risk of replacing another file")
	errEntryChanged = errors.New("it changed on disk since. Refresh and try again")
)

// entryRef is an entry as it was when the user chose what to do with it.
type entryRef struct {
	path string
	info fs.FileInfo
	root bool   // the folder of the window, which may be reached through a link
	gen  uint64 // the folder the window had
}

func (r entryRef) stat() (fs.FileInfo, error) {
	if r.root {
		return os.Stat(r.path)
	}
	return os.Lstat(r.path)
}

// refer returns the entry at path as it is now.
func refer(path string, root bool, gen uint64) (entryRef, error) {
	r := entryRef{path: path, root: root, gen: gen}
	info, err := r.stat()
	if err != nil {
		return r, err
	}
	// Windows reads what tells a file from another when it is first asked:
	// ask now, not once something else may have taken its place.
	os.SameFile(info, info)
	r.info = info
	return r, nil
}

// check tells whether the entry is still the one the user chose.
func (r entryRef) check() error {
	info, err := r.stat()
	if err != nil {
		return err
	}
	if info.Mode().Type() != r.info.Mode().Type() || !os.SameFile(info, r.info) {
		return errEntryChanged
	}
	return nil
}

// makeFile makes an empty file, and fails when path exists.
func makeFile(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	return f.Close()
}

// ---- What is in use ----

// pathUse is a file a tab has open, or the folder of a window.
type pathUse struct {
	path, label string
	folder      bool
}

// pathUses are the files and folders every window has open, sticky notes
// included, as w sees them.
func (g *group) pathUses(w *workspace) []pathUse {
	var uses []pathUse
	for _, o := range g.windows {
		where := "this window"
		switch {
		case o != w && o.sticky:
			where = "a sticky note"
		case o != w:
			where = "another window"
		}
		for _, n := range o.notes {
			if n.path == "" {
				continue
			}
			state := where
			if n.edited {
				state = "unsaved changes, " + where
			}
			uses = append(uses, pathUse{path: n.path, label: fmt.Sprintf("%s (%s)", n.title(), state)})
		}
		if o.folder != nil && o.folder.root != "" {
			if o.sticky {
				where += ", to turn back into a window first"
			}
			uses = append(uses, pathUse{path: o.folder.root, label: fmt.Sprintf("%s (%s)", folderName(o.folder.root), where), folder: true})
		}
	}
	return uses
}

// resolved is path without the links on the way, as far as it exists.
func resolved(path string) string {
	if p, err := realPath(path); err == nil {
		return p
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	return filepath.Join(resolved(dir), filepath.Base(path))
}

// holds reports whether path is the entry r or below it, by whatever name:
// through a link, a mapped drive or a short name too.
func (r entryRef) holds(path string) bool {
	for _, p := range []string{filepath.Clean(path), resolved(path)} {
		for {
			if pathKey(p) == pathKey(r.path) {
				return true
			}
			for _, stat := range []func(string) (fs.FileInfo, error){os.Lstat, os.Stat} {
				if info, err := stat(p); err == nil && os.SameFile(info, r.info) {
					return true
				}
			}
			dir := filepath.Dir(p)
			if dir == p {
				break
			}
			p = dir
		}
	}
	return false
}

// inUseError tells which tabs and windows keep an entry from being renamed
// or trashed.
type inUseError struct{ tabs, folders []string }

func (e *inUseError) Error() string {
	list := func(labels []string) string {
		const most = 8
		text := ""
		for i, l := range labels {
			if i == most {
				return text + fmt.Sprintf("\n• and %d more", len(labels)-most)
			}
			text += "\n• " + l
		}
		return text
	}
	var parts []string
	if len(e.tabs) > 0 {
		parts = append(parts, "Save and close these tabs first:"+list(e.tabs))
	}
	if len(e.folders) > 0 {
		parts = append(parts, "Close this open folder first:"+list(e.folders))
	}
	return strings.Join(parts, "\n\n")
}

// free fails with an inUseError when something in uses is r or below it.
func (r entryRef) free(uses []pathUse) error {
	var e inUseError
	for _, u := range uses {
		if !r.holds(u.path) {
			continue
		}
		if u.folder {
			e.folders = append(e.folders, u.label)
		} else {
			e.tabs = append(e.tabs, u.label)
		}
	}
	if len(e.tabs)+len(e.folders) == 0 {
		return nil
	}
	return &e
}

// errNameInUse is returned for a name an open tab has, whose file is gone.
var errNameInUse = errors.New("a tab has a file of this name open, and may have the only copy of its text")

// unclaimed fails when a tab has path as its file: that file is gone, or
// path could not be taken, and the tab would load what comes in its place
// over the text it has left. below looks for files below path as well, for a
// folder that brings its own.
func unclaimed(path string, below bool, uses []pathUse) error {
	clean, real := filepath.Clean(path), resolved(path)
	for _, u := range uses {
		if u.folder {
			continue
		}
		for _, p := range []string{filepath.Clean(u.path), resolved(u.path)} {
			for _, to := range []string{clean, real} {
				if pathKey(p) == pathKey(to) || below && within(to, p) {
					return errNameInUse
				}
			}
		}
	}
	return nil
}

// fileError tells why something could not be done to an entry named name.
func fileError(err error, name string) string {
	var used *inUseError
	switch {
	case errors.As(err, &used):
		return used.Error()
	case errors.Is(err, errNameInUse):
		return fmt.Sprintf("“%s” is open in a tab, which may have the only copy of its text. Save or close that tab first, or choose another name.", name)
	case errors.Is(err, fs.ErrExist):
		return fmt.Sprintf("“%s” exists already. Choose another name.", name)
	}
	return plainError(err)
}

// ---- Naming ----

type nameAction uint8

const (
	newFile nameAction = iota
	newFolder
	renameEntry
)

// nameDialog asks for the name of a new entry, or a new name.
type nameDialog struct {
	open, busy    *ui.Signal[bool]
	text, problem *ui.Signal[string]
	action        nameAction
	ref           entryRef // the entry to rename, or the folder to make one in
	turn          uint64   // counts the times it opened or closed
}

func newNameDialog() *nameDialog {
	return &nameDialog{open: ui.NewSignal(false), busy: ui.NewSignal(false), text: ui.NewSignal(""), problem: ui.NewSignal("")}
}

func (d *nameDialog) show(action nameAction, ref entryRef) {
	d.turn++
	d.action, d.ref = action, ref
	d.text.Set("")
	if action == renameEntry {
		d.text.Set(filepath.Base(ref.path))
	}
	d.problem.Set("")
	d.busy.Set(false)
	d.open.Set(true)
}

func (d *nameDialog) close() {
	d.turn++
	d.busy.Set(false)
	d.open.Set(false)
}

// title is what the dialog asks, and what its button does.
func (d *nameDialog) title() (title, button string) {
	in := folderName(d.ref.path)
	switch d.action {
	case newFile:
		return "New file in “" + in + "”", "Create"
	case newFolder:
		return "New folder in “" + in + "”", "Create"
	}
	return "Rename “" + in + "”", "Rename"
}

// askName asks for the name of an entry to make in the folder at path, or a
// new one for the entry there.
func (x *explorer) askName(action nameAction, path string) {
	w := x.w
	gen, root, uses := x.gen, path == x.root, w.group().pathUses(w)
	x.async(func() func() {
		ref, err := refer(path, root, gen)
		if err == nil && action == renameEntry {
			err = ref.free(uses)
		}
		return func() {
			if x.gen != gen || w.sticky {
				return
			}
			if err != nil {
				verb := "used"
				if action == renameEntry {
					verb = "renamed"
				}
				tellUser(w, fmt.Sprintf("“%s” can't be %s.", folderName(path), verb), fileError(err, folderName(path)))
				w.group().reloadFolder(filepath.Dir(path))
				return
			}
			x.naming.show(action, ref)
			w.invalidate()
		}
	})
}

// submitName does what the dialog asked the name for.
func (x *explorer) submitName() {
	d, w := x.naming, x.w
	if !d.open.Peek() || d.busy.Peek() {
		return
	}
	action, ref, name := d.action, d.ref, d.text.Peek()
	if ref.gen != x.gen || w.sticky {
		d.close()
		return
	}
	if err := checkName(name, runtime.GOOS); err != nil {
		d.problem.Set(err.Error())
		return
	}
	dir := ref.path
	if action == renameEntry {
		if name == filepath.Base(ref.path) {
			d.close()
			return
		}
		dir = filepath.Dir(ref.path)
	}
	path := filepath.Join(dir, name)
	turn, uses := d.turn, w.group().pathUses(w)
	d.problem.Set("")
	d.busy.Set(true)
	x.async(func() func() {
		err := ref.check()
		if err == nil && action == renameEntry {
			err = ref.free(uses)
		}
		if err == nil {
			err = unclaimed(path, action == renameEntry, uses)
		}
		if err == nil {
			switch action {
			case newFile:
				err = makeFile(path)
			case newFolder:
				err = os.Mkdir(path, 0o777)
			case renameEntry:
				err = renameExclusive(ref.path, path)
			}
		}
		return func() {
			g := w.group()
			if err != nil {
				log.Println("explorer:", err)
				if d.turn == turn {
					d.busy.Set(false)
					d.problem.Set(fileError(err, name))
				} else {
					tellUser(w, "“"+name+"” could not be made.", fileError(err, name))
				}
				g.reloadFolder(dir)
				return
			}
			if d.turn == turn {
				d.close()
			}
			if action == renameEntry {
				g.entryMoved(ref.path, path)
			}
			if x.gen == ref.gen {
				if dir != x.root {
					x.open.Add(dir)
				}
				x.reveal = path
			}
			g.reloadFolder(dir)
			if x.gen == ref.gen && action == newFile && !w.sticky {
				w.open([]string{path})
			}
		}
	})
}

// nameDialogView mounts the dialog.
func (x *explorer) nameDialogView() {
	d := x.naming
	// While the work goes on, the dialog waits for its answer.
	ui.Watch(d.open.Get, func(on, _ bool) {
		if !on && d.busy.Peek() {
			d.open.Set(true)
		}
	})
	ui.Dialog(d.open, func(panel ui.Element) {
		t := ui.Untrack(ui.Current().Theme)
		title, button := d.title()
		panel.Label(title).Style(s.Width(380), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.MaxHeight(s.Percent(100)), s.Padding(t.Space(4)), s.Gap(t.Space(3))).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.Width(s.Fill))
			in := ui.TextInput(d.text).OnSubmit(x.submitName)
			in.OnChange(func() { d.problem.Set("") }).Label("Name").Style(s.Width(s.Fill), s.MinWidth(0)).AutoFocus()
			if d.action == renameEntry {
				// The name without its extension, which stays more often.
				name := d.text.Peek()
				end := len([]rune(name))
				if ext := filepath.Ext(name); ext != name && !d.ref.info.IsDir() {
					end -= len([]rune(ext))
				}
				in.SetTextSelection(0, end)
			}
			ui.Show(func() bool { return d.problem.Get() != "" }, func() {
				ui.Text(d.problem.Get).Role(ui.RoleStatus).Style(s.Width(s.Fill), s.FontSize(t.FontSize-1), s.TextColor(s.Palette.Danger))
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Justify(s.End), s.NoShrink(true)).Children(func() {
				ui.Button("Cancel").Disabled(d.busy).OnClick(d.close)
				ui.PrimaryButton(button).Disabled(d.busy).OnClick(x.submitName)
			})
		})
	})
}

// ---- Trash ----

// trashName is what the platform calls the trash.
func trashName(goos string) string {
	if goos == "windows" {
		return "Recycle Bin"
	}
	return "Trash"
}

// confirmTrash asks whether to move the entry r to the trash. It runs on a
// goroutine; tests replace it.
var confirmTrash = func(w *workspace, r entryRef) bool {
	bin := trashName(runtime.GOOS)
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: w.win, Type: mygo.MessageWarning, Buttons: []string{"Move to " + bin, "Cancel"}, CancelButton: 1, DestructiveButtons: []int{0},
		Message: fmt.Sprintf("Move “%s” to the %s?", filepath.Base(r.path), bin),
		Detail:  trashDetail(r),
	})
	return err == nil && res.Button == 0
}

// trashDetail names what goes to the trash.
func trashDetail(r entryRef) string {
	switch {
	case r.info.IsDir():
		return r.path + "\n\nThe folder goes with everything in it."
	case !r.info.Mode().IsRegular():
		return r.path + "\n\nThis is a link: what it points to stays."
	}
	return r.path
}

// trashEntry moves the entry at path to the trash, once the user agrees to.
// One the system can't put there stays.
func (x *explorer) trashEntry(path string) {
	w, g := x.w, x.w.group()
	gen, uses := x.gen, g.pathUses(w)
	name, dir := filepath.Base(path), filepath.Dir(path)
	if path == x.root {
		return
	}
	failed := func(err error) {
		log.Println("explorer:", err)
		tellUser(w, fmt.Sprintf("“%s” can't be moved to the %s.", name, trashName(runtime.GOOS)), fileError(err, name))
	}
	x.async(func() func() {
		ref, err := refer(path, false, gen)
		if err == nil {
			err = ref.free(uses)
		}
		if err != nil {
			return func() { failed(err); g.reloadFolder(dir) }
		}
		if !confirmTrash(w, ref) {
			return func() {}
		}
		return func() {
			if x.gen != gen || w.sticky || w.closed {
				return
			}
			uses, trash := g.pathUses(w), x.trash
			// The system's trash holds up the windows while a large folder
			// goes there: tell why, and let that show first.
			told := ref.info.IsDir() && x.toast != nil
			if told {
				x.toast(fmt.Sprintf("Moving “%s” to the %s…", name, trashName(runtime.GOOS)))
			}
			x.async(func() func() {
				if told {
					time.Sleep(150 * time.Millisecond)
				}
				err := ref.check()
				if err == nil {
					err = ref.free(uses)
				}
				if err == nil {
					err = trash(path)
				}
				return func() {
					if err != nil {
						failed(err)
					}
					g.reloadFolder(dir)
				}
			})
		}
	})
}

// ---- After a change ----

// reloadFolder reads dir again in every window whose tree has it.
func (g *group) reloadFolder(dir string) {
	key := pathKey(dir)
	for _, w := range g.windows {
		x := w.folder
		if x == nil || x.root == "" {
			continue
		}
		for p, d := range x.dirs {
			if pathKey(p) == key {
				d.stop()
				d.stale = true
			}
		}
		x.sync()
	}
}

// entryMoved keeps what was expanded below from expanded, now that it is to.
func (g *group) entryMoved(from, to string) {
	for _, w := range g.windows {
		x := w.folder
		if x == nil {
			continue
		}
		x.moved(from, to)
	}
}

func (x *explorer) moved(from, to string) {
	var open []string
	for _, p := range x.open.PeekKeys() {
		if p != x.root && within(from, p) {
			open = append(open, to+p[len(from):])
		}
	}
	x.forget(from)
	for _, p := range open {
		x.open.Add(p)
	}
}

// ---- Rows and their menus ----

// openEntry opens a file in a tab, or shows the tab that has it.
func (x *explorer) openEntry(it treeItem) {
	w := x.w
	if n := w.active(); n != nil && n.path == it.path {
		w.focusEditor()
		return
	}
	x.async(func() func() {
		info, err := os.Stat(it.path)
		return func() {
			switch {
			case w.closed:
			case err == nil && info.IsDir():
				tellUser(w, fmt.Sprintf("“%s” is a link to a folder.", it.name), "Explorer does not follow links. Choose File > Open Folder to open it:\n"+it.path)
			case err == nil && !info.Mode().IsRegular():
				tellUser(w, fmt.Sprintf("“%s” is not a file that can be opened.", it.name), it.path)
			default:
				w.open([]string{it.path})
			}
		}
	})
}

// pathItems adds what the menus of the folder and of its entries share.
func pathItems(m *ui.Menu, c *ui.Context, path string) {
	m.Item("Copy Path").OnClick(func() { c.WriteClipboard(path) })
	m.Item("Reveal in " + fileManager(runtime.GOOS)).OnClick(func() { revealPath(path) })
}

func (x *explorer) newItems(m *ui.Menu, dir string) {
	m.Item("New File…").OnClick(func() { x.askName(newFile, dir) })
	m.Item("New Folder…").OnClick(func() { x.askName(newFolder, dir) })
	m.Separator()
}

// rootMenu fills m for the folder of the window.
func (x *explorer) rootMenu(m *ui.Menu, c *ui.Context) {
	if x.root == "" {
		return
	}
	if d := x.dirs[x.root]; d != nil && d.loaded {
		x.newItems(m, x.root)
	}
	pathItems(m, c, x.root)
	m.Separator()
	m.Item("Open Folder…").OnClick(x.w.openFolderDialog)
	m.Item("Close Folder").OnClick(x.w.closeFolder)
}

// entryMenu fills m for the entry it.
func (x *explorer) entryMenu(m *ui.Menu, c *ui.Context, it treeItem) {
	if it.kind == kindDir {
		x.newItems(m, it.path)
	}
	pathItems(m, c, it.path)
	m.Separator()
	m.Item("Rename…").OnClick(func() { x.askName(renameEntry, it.path) })
	m.Item("Move to " + trashName(runtime.GOOS)).Danger().OnClick(func() { x.trashEntry(it.path) })
}

// tellUser tells why something was not done, without waiting; tests replace
// it.
var tellUser = func(w *workspace, message, detail string) {
	log.Println(message, detail)
	if w.win == nil {
		return
	}
	go mygo.Dialog.Message(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageWarning, Message: message, Detail: detail})
}

// openDropped opens the files dropped on the window in tabs, and the first
// folder in Explorer. A sticky note leaves folders.
func (w *workspace) openDropped(paths []string) {
	if dirs := droppedFolders(paths); len(dirs) > 0 && !w.sticky {
		note := ""
		if len(dirs) > 1 {
			note = fmt.Sprintf("Opened “%s”. A window shows one folder at a time.", folderName(dirs[0]))
		}
		w.explorer().openFolder(dirs[0], note)
	}
	if files := fileArgs(paths, ""); len(files) > 0 {
		w.open(files)
	}
}
