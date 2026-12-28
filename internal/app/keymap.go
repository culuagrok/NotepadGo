package app

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type shortcut struct{ first, second ui.KeyShortcut }

func (k shortcut) String() string {
	if k.second.IsZero() {
		return displayKey(k.first)
	}
	return displayKey(k.first) + ", " + displayKey(k.second)
}

func (k shortcut) text() string {
	return strings.TrimSpace(keyName(k.first) + " " + keyName(k.second))
}

func parseShortcut(text string) (shortcut, error) {
	var k shortcut
	parts := strings.Fields(text)
	if len(parts) < 1 || len(parts) > 2 {
		return k, fmt.Errorf("use one or two keys, like Ctrl+K Ctrl+D")
	}
	for i, s := range parts {
		v, err := parseKey(s)
		if err != nil || v.IsZero() {
			return k, fmt.Errorf("unknown key %q", s)
		}
		if i == 0 {
			if v.Mods&^ui.Shift == 0 && (v.Key >= ui.KeyMinus && v.Key <= ui.KeyZ || v.Key == ui.KeySpace) {
				return k, fmt.Errorf("add a modifier so typing still works")
			}
			k.first = v
		} else {
			k.second = v
		}
	}
	return k, nil
}

type keyEntry struct {
	Command  string   `json:"command"`
	Scope    string   `json:"scope,omitempty"`
	Platform string   `json:"platform,omitempty"`
	Keys     []string `json:"keys"`
}

type keyFile struct {
	Schema   string     `json:"$schema,omitempty"`
	Version  int        `json:"version"`
	Bindings []keyEntry `json:"bindings"`
}

type commandInfo struct{ id, title, scope, keywords string }

type bindings map[string][]shortcut
type keymap struct {
	list             []commandInfo
	info             map[string]commandInfo
	defaults, active bindings
	file             keyFile
	editorBindings   []editor.Binding
	routes           map[string]map[shortcut]string
}

var tabIDs = map[string]string{
	"Close Others": "tab.closeOthers", "Close Tabs to the Right": "tab.closeRight",
	"Move to New Window": "tab.move", "Open as Sticky Note": "tab.sticky", "Copy Full Path": "tab.copyPath",
	"Copy File Name": "tab.copyName", "Show in Folder": "tab.reveal",
}

func (c conversion) commandID() string {
	if c.decode != nil {
		if c.key.Key == ui.KeyF6 {
			return "convert.base64"
		}
		return "convert.uudecode"
	}
	return "convert." + c.source + "." + c.target
}

var menuIDs = map[string]string{
	"New Tab": "file.new", "New Window": "file.newWindow", "New Workspace": "file.newWorkspace", "Open…": "file.open", "Save": "file.save",
	"Save As…": "file.saveAs", "Save All": "file.saveAll", "Revert": "file.revert", "Close Tab": "file.close", "Close All Tabs": "file.closeAll",
	"Preferences…": "preferences.settings", "Keyboard Shortcuts…": "preferences.keys",
	"Find…": "find.open", "Find Next": "find.next", "Find Previous": "find.previous", "Find All": "find.all", "Replace…": "find.replace", "Replace Next": "find.replaceNext", "Use Selection for Find": "find.selection", "Find in Selection": "find.inSelection", "Go to Line…": "find.goToLine", searchNotesLabel: "find.allNotes", reopenClosedLabel: "file.reopenClosed",
	"Toggle Light/Dark": "view.toggleTheme", "Zoom In": "view.zoomIn", "Zoom Out": "view.zoomOut", "Restore Default Zoom": "view.resetZoom", "Next Tab": "tab.next", "Previous Tab": "tab.previous",
	"About " + appName: "help.about", useStableProfileLabel: "help.profile", useTestProfileLabel: "help.profile",
}

func menuCommandID(it *mygo.MenuItem, path string) string {
	switch it.Role {
	case mygo.RoleQuit:
		return "file.quit"
	case mygo.RoleMinimize:
		return "window.minimize"
	case mygo.RoleUndo, mygo.RoleRedo, mygo.RoleCut, mygo.RoleCopy, mygo.RolePaste, mygo.RoleSelectAll:
		return "editor." + string(it.Role)
	}
	if it.Role != "" {
		return ""
	}
	switch it.ID {
	case "word-wrap":
		return "view.toggleWordWrap"
	case "open-folder":
		return "file.openFolder"
	case "close-folder":
		return "file.closeFolder"
	case "close-workspace":
		return "file.closeWorkspace"
	case "next-workspace":
		return "workspace.next"
	case "previous-workspace":
		return "workspace.previous"
	case "merge-windows":
		return "workspace.mergeWindows"
	}
	if it.ID != "" {
		return "view." + it.ID
	}
	if path == "Help" && menuIDs[it.Label] == "" {
		return "help.updates"
	}
	return menuIDs[it.Label]
}

func commandScope(id string) string {
	switch strings.SplitN(id, ".", 2)[0] {
	case "editor", "selection", "text", "edit", "convert":
		return "editor"
	case "findPanel":
		return "find"
	case "query", "replacement":
		return strings.SplitN(id, ".", 2)[0]
	case "background":
		return "background"
	case "panel":
		return "panel"
	}
	return "window"
}

func newKeymap() *keymap {
	m := &keymap{info: map[string]commandInfo{}, defaults: bindings{}, file: keyFile{Version: 1, Bindings: []keyEntry{}}}
	add := func(id, title, words string, keys ...string) {
		c := commandInfo{id, title, commandScope(id), words}
		m.list = append(m.list, c)
		m.info[id] = c
		for _, s := range keys {
			k, err := parseShortcut(s)
			if err != nil {
				panic(err)
			}
			m.defaults[id] = append(m.defaults[id], k)
		}
	}
	// Collect metadata only. Live handlers are always resolved against the current window.
	w := newGroup(nil).newWorkspace()
	w.notes = []*note{{ws: w, find: newFindPanel()}}
	a := w.collectCommands(nil, nil, nil, true)
	add("window.commandPalette", "Command Palette", "search commands", "CmdOrCtrl+Shift+P")
	for _, it := range a.items {
		id := it.ID
		if id == "" {
			continue
		}
		add(id, it.Title, it.Keywords)
		if !it.Shortcut.IsZero() && !strings.HasPrefix(id, "editor.") {
			m.defaults[id] = []shortcut{{first: it.Shortcut}}
		}
	}
	add("findPanel.regex", "Toggle Regular Expression", "regex", "Alt+R")
	add("findPanel.case", "Toggle Match Case", "sensitive", "Alt+C")
	add("findPanel.word", "Toggle Whole Word", "search", "Alt+W")
	add("findPanel.close", "Close Find Panel", "search", "Escape")
	add("findPanel.all", "Select All Find Results", "find all", "Alt+Enter")
	add("query.next", "Next Match in Find Field", "enter", "Enter")
	add("query.previous", "Previous Match in Find Field", "shift", "Shift+Enter")
	add("replacement.replace", "Replace Match in Replace Field", "replace", "Enter")
	add("replacement.replaceAll", "Replace All", "replace", "CmdOrCtrl+Enter")
	add("panel.close", "Close Settings Panel", "paper background", "Escape")
	add("background.done", "Finish Moving Background", "image", "Enter", "Escape")
	for _, dir := range []string{"Left", "Right", "Up", "Down"} {
		add("background."+strings.ToLower(dir), "Move Background "+dir, "image", dir)
	}
	extra := func(id, key string) {
		k, err := parseShortcut(key)
		if err != nil {
			panic(err)
		}
		m.defaults[id] = append(m.defaults[id], k)
	}
	extra("selection.skipNext", "CmdOrCtrl+K CmdOrCtrl+D")
	extra("tab.next", "Ctrl+Tab")
	extra("tab.previous", "Ctrl+Shift+Tab")
	extra("preferences.keys", "CmdOrCtrl+K CmdOrCtrl+S")
	if runtime.GOOS == "darwin" {
		extra("find.replace", "Super+Alt+F")
		extra("find.goToLine", "Ctrl+G")
		extra("find.previous", "Super+Shift+G")
		extra("view.toggleWordWrap", "Super+K Z")
	}
	if runtime.GOOS != "windows" {
		extra("file.quit", "CmdOrCtrl+Q")
	}
	add("help.about", "About "+appName, "version")
	if !testBuild {
		add("help.updates", "Check for Updates…", "version")
	} else {
		add("help.profile", profileLabel(), "profile settings session")
	}
	for _, b := range append(editor.DefaultBindings(), selectionBindings...) {
		id := "editor." + b.Command.String()
		if b.Command == editor.FindInSelection {
			id = "find.inSelection"
		}
		if _, ok := m.info[id]; !ok || b.Command == editor.SelectAllMatches && b.Key == ui.KeyL {
			continue
		}
		k := shortcut{ui.KeyShortcut{Mods: b.Mods, Key: b.Key}, ui.KeyShortcut{Mods: b.ThenMods, Key: b.ThenKey}}
		if !slices.Contains(m.defaults[id], k) {
			m.defaults[id] = append(m.defaults[id], k)
		}
	}
	m.active = maps.Clone(m.defaults)
	m.compile()
	return m
}

func (m *keymap) compile() {
	// Mask removed defaults, including built-in chord prefixes and menu shortcuts.
	m.routes = map[string]map[shortcut]string{}
	for id, ks := range m.active {
		scope := m.info[id].scope
		if m.routes[scope] == nil {
			m.routes[scope] = map[shortcut]string{}
		}
		for _, k := range ks {
			m.routes[scope][k] = id
			if !k.second.IsZero() {
				m.routes[scope][shortcut{first: k.first}] = "prefix"
			}
		}
	}
	byKey := map[ui.KeyShortcut]editor.Command{}
	for _, b := range editor.DefaultBindings() {
		byKey[ui.KeyShortcut{Mods: b.Mods, Key: b.Key}] = editor.NoCommand
	}
	for id, keys := range m.active {
		if !strings.HasPrefix(id, "editor.") {
			continue
		}
		cmd, _ := editor.CommandNamed(strings.TrimPrefix(id, "editor."))
		for _, k := range keys {
			if k.second.IsZero() {
				byKey[k.first] = cmd
			}
		}
	}
	m.editorBindings = nil
	for k, cmd := range byKey {
		m.editorBindings = append(m.editorBindings, editor.Binding{Mods: k.Mods, Key: k.Key, Command: cmd})
	}
}

func clashes(a, b shortcut) bool {
	return a.first == b.first && (a.second == b.second || a.second.IsZero() || b.second.IsZero())
}

func overlaps(a, b string) bool {
	field := func(x string) bool { return x == "query" || x == "replacement" }
	return a == b || a == "window" || b == "window" || a == "find" && field(b) || b == "find" && field(a)
}

func (m *keymap) conflicts(id string, k shortcut) []commandInfo {
	var out []commandInfo
	for _, c := range m.list {
		if c.id != id && overlaps(c.scope, m.info[id].scope) && slices.ContainsFunc(m.active[c.id], func(v shortcut) bool { return clashes(k, v) }) {
			out = append(out, c)
		}
	}
	return out
}

// lateDefaults are the commands that got their default keys after people
// could choose keys of their own.
var lateDefaults = []string{"find.allNotes", "file.reopenClosed", "view.explorer"}

func (m *keymap) resolve(file keyFile) (*keymap, error) {
	if file.Version != 1 || file.Bindings == nil {
		return nil, fmt.Errorf("expected version 1 and a bindings array")
	}
	out := *m
	out.active = maps.Clone(m.defaults)
	out.file = file
	seen := map[[2]string]bool{}
	for _, platform := range []string{"", runtime.GOOS} {
		for _, e := range file.Bindings {
			if !slices.Contains([]string{"", "windows", "darwin", "linux"}, e.Platform) {
				return nil, fmt.Errorf("unknown platform %q", e.Platform)
			}
			if e.Platform != platform {
				continue
			}
			id := e.Command
			info, ok := m.info[id]
			if !ok {
				return nil, fmt.Errorf("unknown command %q", id)
			}
			if e.Scope != "" && e.Scope != info.scope {
				return nil, fmt.Errorf("%s requires scope %s", id, info.scope)
			}
			pair := [2]string{id, platform}
			if seen[pair] || e.Keys == nil {
				return nil, fmt.Errorf("%s needs one keys array per platform", id)
			}
			seen[pair] = true
			var keys []shortcut
			for _, s := range e.Keys {
				k, err := parseShortcut(s)
				if err != nil {
					return nil, fmt.Errorf("%s • %w", id, err)
				}
				if slices.ContainsFunc(keys, func(v shortcut) bool { return clashes(k, v) }) {
					return nil, fmt.Errorf("%s has overlapping keys", id)
				}
				keys = append(keys, k)
			}
			out.active[id] = keys
		}
	}
	// A key the user gave another command before these had one stays theirs.
	for _, id := range lateDefaults {
		if seen[[2]string{id, ""}] || seen[[2]string{id, runtime.GOOS}] {
			continue
		}
		out.active[id] = slices.DeleteFunc(slices.Clone(out.active[id]), func(k shortcut) bool {
			return slices.ContainsFunc(out.conflicts(id, k), func(c commandInfo) bool {
				return seen[[2]string{c.id, ""}] || seen[[2]string{c.id, runtime.GOOS}]
			})
		})
	}
	for _, c := range out.list {
		for _, k := range out.active[c.id] {
			if others := out.conflicts(c.id, k); len(others) > 0 {
				return nil, fmt.Errorf("%s is assigned to both %s and %s", k, c.title, others[0].title)
			}
		}
	}
	out.compile()
	return &out, nil
}

func (m *keymap) change(id string, keys []shortcut, reset bool) keyFile {
	f := m.file
	f.Bindings = slices.Clone(f.Bindings)
	set := func(id string, ks []shortcut, remove bool) {
		platform := ""
		for _, e := range f.Bindings {
			if e.Command == id && e.Platform == runtime.GOOS {
				platform = e.Platform
			}
		}
		f.Bindings = slices.DeleteFunc(f.Bindings, func(e keyEntry) bool {
			return e.Command == id && (e.Platform == platform || remove && e.Platform == "")
		})
		if !remove {
			names := []string{}
			for _, k := range ks {
				names = append(names, k.text())
			}
			f.Bindings = append(f.Bindings, keyEntry{id, m.info[id].scope, platform, names})
		}
	}
	if reset {
		keys = m.defaults[id]
	}
	for _, other := range m.list {
		if other.id == id || !overlaps(m.info[id].scope, other.scope) {
			continue
		}
		old := m.active[other.id]
		keep := slices.DeleteFunc(slices.Clone(old), func(a shortcut) bool {
			return slices.ContainsFunc(keys, func(b shortcut) bool { return clashes(a, b) })
		})
		if len(old) != len(keep) {
			set(other.id, keep, false)
		}
	}
	set(id, keys, reset)
	return f
}

type pendingKeys struct {
	prefix ui.KeyShortcut
	scope  string
	until  time.Time
}

func (w *workspace) firstKey(id string) ui.KeyShortcut {
	if p := w.group().prefs; p != nil {
		if ks := p.keys.active[id]; len(ks) > 0 && ks[0].second.IsZero() {
			return ks[0].first
		}
	}
	return ui.KeyShortcut{}
}

func (w *workspace) dispatch(scope string, key ui.KeyShortcut) bool {
	return w.route(scope, key, nil)
}

func (w *workspace) route(scope string, key ui.KeyShortcut, local func(string) bool) bool {
	p := w.group().prefs
	if p == nil || key.IsZero() {
		return false
	}
	pending := w.chordState
	w.chordState = pendingKeys{}
	chord := pending.scope == scope && time.Now().Before(pending.until)
	k := shortcut{first: key}
	if chord {
		if key.Key == ui.KeyEscape {
			return true
		}
		k = shortcut{pending.prefix, key}
	}
	id := p.keys.routes[scope][k]
	if id == "" && (scope == "query" || scope == "replacement") {
		id = p.keys.routes["find"][k]
	}
	if id == "" {
		id = p.keys.routes["window"][k]
	}
	if id == "" {
		return chord
	}
	if id == "prefix" {
		w.chordState = pendingKeys{key, scope, time.Now().Add(2 * time.Second)}
		return true
	}
	if !chord && strings.HasPrefix(id, "editor.") {
		return false
	}
	if local != nil && local(id) {
		return true
	}
	return w.runAction != nil && w.runAction(id)
}

func (w *workspace) registerKeys() {
	if p := w.group().prefs; p != nil {
		ui.DynamicOn(p.keyVersion.Get, func(uint64) {
			seen := map[ui.KeyShortcut]bool{}
			for id, ks := range p.keys.active {
				if p.keys.info[id].scope != "window" {
					continue
				}
				for _, k := range ks {
					if !seen[k.first] {
						ui.Shortcut(k.first.Mods, k.first.Key, func() { w.dispatch("window", k.first) })
						seen[k.first] = true
					}
				}
			}
		})
		return
	}
	// Standalone workspaces in tests have no preference files or native menu.
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyP, func() { w.runAction("window.commandPalette") })
	ui.Shortcut(ui.Cmd, ui.KeyP, func() { w.runAction("window.quickOpen") })
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyP, w.togglePaper)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyF, w.searchNotes)
	ui.Shortcut(ui.Cmd, ui.KeyB, w.toggleExplorer)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyT, w.reopenClosed)
	ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { w.cycle(1) })
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { w.cycle(-1) })
	for _, c := range conversions {
		if !c.key.IsZero() {
			ui.Shortcut(c.key.Mods, c.key.Key, func() { w.convert(c) })
		}
	}
}

func (m *keymap) syncMenus(items []*mygo.MenuItem) {
	tails := map[ui.KeyShortcut]bool{}
	for _, ks := range m.active {
		for _, k := range ks {
			if !k.second.IsZero() {
				tails[k.second] = true
			}
		}
	}
	var visit func([]*mygo.MenuItem, string)
	visit = func(list []*mygo.MenuItem, path string) {
		for _, it := range list {
			if len(it.Submenu) > 0 {
				visit(it.Submenu, strings.TrimSpace(path+" "+it.Label))
				continue
			}
			id := menuCommandID(it, path)
			if _, ok := m.info[id]; !ok {
				continue
			}
			accel := ""
			if keys := m.active[id]; len(keys) > 0 && keys[0].second.IsZero() && !tails[keys[0].first] {
				accel = keys[0].first.Accelerator()
			}
			if it.Accelerator != accel {
				old, _ := ui.ParseKeyShortcut(it.Accelerator)
				next, _ := ui.ParseKeyShortcut(accel)
				if !old.IsZero() && old == next {
					continue
				}
				it.SetAccelerator(accel)
			}
		}
	}
	visit(items, "")
}

// MyGo's native accelerators cover fewer keys than the code editor.
var extraKeyNames = map[ui.Key]string{
	ui.KeyInsert: "Insert", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBackquote: "Backquote", ui.KeyBackslash: "\\",
}

func keyName(k ui.KeyShortcut) string {
	if name := extraKeyNames[k.Key]; name != "" {
		k.Key = ui.KeyA
		return strings.TrimRight(k.Accelerator(), "Aa") + name
	}
	if k.Key >= ui.KeyA && k.Key <= ui.KeyZ {
		s := k.Accelerator()
		return s[:len(s)-1] + strings.ToUpper(s[len(s)-1:])
	}
	return k.Accelerator()
}

func displayKey(k ui.KeyShortcut) string {
	if name := extraKeyNames[k.Key]; name != "" {
		k.Key = ui.KeyA
		return strings.TrimSuffix(k.String(), "A") + name
	}
	return k.String()
}

func parseKey(s string) (ui.KeyShortcut, error) {
	pos := strings.LastIndexByte(s, '+') + 1
	if strings.EqualFold(s[pos:], "Comma") {
		s = s[:pos] + ","
	}
	for key, name := range extraKeyNames {
		if strings.EqualFold(name, s[pos:]) {
			v, err := ui.ParseKeyShortcut(s[:pos] + "A")
			v.Key = key
			return v, err
		}
	}
	return ui.ParseKeyShortcut(s)
}

// Labels follow a rebinding even when the underlying view stays mounted.
func (w *workspace) keyTip(label, id string) func() string {
	return func() string {
		if w != nil && w.group().prefs != nil {
			p := w.group().prefs
			p.keyVersion.Get()
			if ks := p.keys.active[id]; len(ks) > 0 {
				return label + " (" + ks[0].String() + ")"
			}
		}
		return label
	}
}
