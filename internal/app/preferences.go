package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	settingsFile = iota
	shortcutsFile
)

var configNames = [2]string{"settings.json", "keybindings.json"}

type preferences struct {
	g                   *group
	dir                 string
	defs                []setting
	current             values
	keys                *keymap
	keyVersion, version *ui.Signal[uint64]
	raw                 [2][]byte
	problem             [2]string
	window              *mygo.Window
	page                *ui.Signal[int]
	anchor              [2]*ui.Signal[string]
}

func newPreferences(g *group, dir string) *preferences {
	p := &preferences{g: g, dir: dir, defs: g.definitions(), keys: newKeymap(), keyVersion: ui.NewSignal[uint64](0), version: ui.NewSignal[uint64](0), page: ui.NewSignal(0)}
	p.anchor = [2]*ui.Signal[string]{ui.NewSignal(""), ui.NewSignal("")}
	p.current = p.defaults()
	return p
}

func (p *preferences) defaults() values {
	v := values{}
	for _, s := range p.defs {
		v[s.key] = s.initial
	}
	return v
}

func (p *preferences) capture() values {
	v := maps.Clone(p.current)
	for _, s := range p.defs {
		if s.read != nil {
			v[s.key] = s.read()
		}
	}
	return v
}

func (p *preferences) overrides(v values) values {
	out := values{"version": 1, "$schema": schemaName(0)}
	for _, s := range p.defs {
		if v[s.key] != s.initial {
			out[s.key] = v[s.key]
		}
	}
	return out
}

func (p *preferences) path(i int) string { return filepath.Join(p.dir, configNames[i]) }

func jsonBytes(v any) []byte {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}

// encoding/json normally accepts repeated fields and silently picks the last one.
func checkJSON(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("save the file as UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	var value func(int) error
	value = func(depth int) error {
		if depth > 16 {
			return errors.New("too many nested values")
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		if t == nil {
			return errors.New("remove an override instead of setting it to null")
		}
		if t != json.Delim('{') && t != json.Delim('[') {
			return nil
		}
		seen := map[string]bool{}
		for d.More() {
			if t == json.Delim('{') {
				name, err := d.Token()
				if err != nil {
					return err
				}
				k, ok := name.(string)
				if !ok {
					return errors.New("expected a property name")
				}
				if seen[k] {
					return fmt.Errorf("duplicate property %q", k)
				}
				seen[k] = true
			}
			if err := value(depth + 1); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	}
	if err := value(0); err != nil {
		return fmt.Errorf("line %d • %w", 1+bytes.Count(data[:d.InputOffset()], []byte("\n")), err)
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("expected a single JSON object")
	}
	return nil
}

func (p *preferences) decode(i int, data []byte) (values, *keymap, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if err := checkJSON(data); err != nil {
		return nil, nil, err
	}
	if i == shortcutsFile {
		var f keyFile
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		if err := d.Decode(&f); err != nil {
			return nil, nil, err
		}
		m, err := p.keys.resolve(f)
		return nil, m, err
	}
	var input values
	if err := json.Unmarshal(data, &input); err != nil {
		return nil, nil, err
	}
	if input["version"] != float64(1) {
		return nil, nil, errors.New("expected version 1")
	}
	delete(input, "version")
	if x, ok := input["$schema"]; ok {
		if _, ok := x.(string); !ok {
			return nil, nil, errors.New("expected a schema path")
		}
		delete(input, "$schema")
	}
	v := p.defaults()
	for _, s := range p.defs {
		if x, ok := input[s.key]; ok {
			if err := s.validate(x); err != nil {
				return nil, nil, fmt.Errorf("%s • %w", s.key, err)
			}
			v[s.key] = x
			delete(input, s.key)
		}
	}
	for k := range input {
		return nil, nil, fmt.Errorf("unknown setting %q", k)
	}
	return v, nil, nil
}

func (p *preferences) notify() {
	p.version.Update(inc)
	if p.window != nil {
		p.window.Invalidate()
	}
}

func (p *preferences) apply(i int, data []byte, v values, m *keymap) {
	p.raw[i] = data
	p.problem[i] = ""
	if i == shortcutsFile {
		p.keys = m
		if menu != nil {
			m.syncMenus(menu.Items())
		}
		for _, w := range p.g.windows {
			w.chordState = pendingKeys{}
		}
		p.keyVersion.Update(inc)
	} else {
		oldLead := p.g.reminderLead()
		p.current = v
		for _, s := range p.defs {
			if s.apply != nil {
				s.apply(v[s.key])
			}
		}
		// Retain exact float32 values from the editor for future change detection.
		p.current = p.capture()
		if p.g.reminders != nil && oldLead != p.g.reminderLead() {
			p.g.resetReminderTimer()
		}
		if w := p.g.target(); w != nil {
			syncMenus(w.active())
		}
	}
	p.notify()
	p.g.redraw()
}

func (p *preferences) read(i int, data []byte) {
	v, m, err := p.decode(i, data)
	if err != nil {
		if len(p.raw[i]) > 0 && p.problem[i] == "" {
			if backupErr := writeAtomic(p.path(i)+".bak", p.raw[i]); backupErr != nil {
				log.Println(backupErr)
			}
		}
		p.raw[i] = data
		p.problem[i] = err.Error()
		p.notify()
		log.Println(configNames[i], err)
		return
	}
	p.apply(i, data, v, m)
}

func readConfig(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

func (p *preferences) write(i int, data []byte) error {
	path := p.path(i)
	for _, w := range p.g.windows {
		for _, n := range w.notes {
			if strings.EqualFold(filepath.Clean(n.path), path) && (n.edited || n.saving || n.code.Buffer.Version() != n.seen) {
				return fmt.Errorf("save or close the edited %s tab first", configNames[i])
			}
		}
	}
	old, err := readConfig(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(old, p.raw[i]) {
		return errors.New("file changed on disk • reload before saving")
	}
	if len(old) > 0 {
		suffix := ".bak"
		if p.problem[i] != "" {
			suffix = ".invalid.bak"
		}
		if err := writeAtomic(path+suffix, old); err != nil {
			return err
		}
	}
	return writeAtomic(path, data)
}

func (p *preferences) save(i int, data []byte) error {
	v, m, err := p.decode(i, data)
	if err != nil {
		return err
	}
	if err = p.write(i, data); err != nil {
		return err
	}
	p.apply(i, data, v, m)
	return nil
}

func (p *preferences) edit(i int, doc any) error {
	if p.problem[i] != "" {
		return fmt.Errorf("repair %s before editing • %s", configNames[i], p.problem[i])
	}
	return p.save(i, jsonBytes(doc))
}

// Existing menu and panel controls are already coalesced by session saves.
func (g *group) saveOptions() {
	p := g.prefs
	if p == nil || p.problem[0] != "" {
		return
	}
	v := p.capture()
	if maps.Equal(v, p.current) {
		return
	}
	data := jsonBytes(p.overrides(v))
	if err := p.write(0, data); err != nil {
		log.Println("settings:", err)
		return
	}
	p.raw[0], p.current = data, v
	p.notify()
}

func (g *group) loadPreferences() {
	if g.session == nil {
		return
	}
	p := newPreferences(g, filepath.Join(filepath.Dir(g.session.dir), "User"))
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		log.Println(err)
		return
	}
	g.prefs = p
	p.initialize()
	if menu != nil && p.problem[1] != "" {
		p.keys.syncMenus(menu.Items())
	}
	// Poll file contents so atomic renames and same-size edits work on each OS.
	// Only the main thread touches preferences or UI signals.
	go func(dir string) {
		tick := time.NewTicker(750 * time.Millisecond)
		defer tick.Stop()
		var prev [2][]byte
		for range tick.C {
			for i, name := range configNames {
				data, err := readConfig(filepath.Join(dir, name))
				if err != nil || bytes.Equal(data, prev[i]) && (data == nil) == (prev[i] == nil) {
					continue
				}
				prev[i] = data
				mygo.RunOnMain(func() {
					if g.quitting || bytes.Equal(data, p.raw[i]) && (data == nil) == (p.raw[i] == nil) {
						return
					}
					if now, err := readConfig(p.path(i)); err != nil || !bytes.Equal(data, now) {
						return
					}
					if data == nil {
						data = p.empty(i)
						if err := writeAtomic(p.path(i), data); err != nil {
							return
						}
					}
					p.read(i, data)
				})
			}
		}
	}(p.dir)
}

func (p *preferences) empty(i int) []byte {
	if i == settingsFile {
		return jsonBytes(values{"version": 1, "$schema": schemaName(0)})
	}
	return jsonBytes(keyFile{Schema: schemaName(1), Version: 1, Bindings: []keyEntry{}})
}

func (p *preferences) initialize() {
	p.writeSchemas()
	for i := range configNames {
		path := p.path(i)
		data, err := readConfig(path)
		if err == nil && data == nil {
			data = p.empty(i)
			if i == settingsFile {
				if _, statErr := os.Stat(path + ".migrated"); errors.Is(statErr, os.ErrNotExist) {
					data = jsonBytes(p.overrides(p.capture()))
				}
			}
			err = writeAtomic(path, data)
		}
		if err != nil {
			p.problem[i] = err.Error()
			continue
		}
		p.read(i, data)
		if i == settingsFile && p.problem[i] == "" {
			if _, err := os.Stat(path + ".migrated"); errors.Is(err, os.ErrNotExist) {
				if err := writeAtomic(path+".migrated", data); err != nil {
					log.Println("migration backup:", err)
				}
			}
		}
	}
}
