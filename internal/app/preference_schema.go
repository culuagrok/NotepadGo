package app

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Generate the schema files beside the overrides, for JSON editors that
// support completion. Runtime validation also checks actual key collisions.
func (p *preferences) schema(i int) []byte {
	props := values{"version": values{"const": 1}, "$schema": values{"type": "string"}}
	required := []string{"version"}
	if i == settingsFile {
		for _, d := range p.defs {
			field := values{"title": d.label, "description": d.hint, "default": d.initial}
			switch d.initial.(type) {
			case string:
				field["type"] = "string"
				if len(d.choices) > 0 {
					field["enum"] = d.choices
				}
			case bool:
				field["type"] = "boolean"
			case float64:
				field["type"] = "integer"
				if d.fractional {
					field["type"] = "number"
				}
				field["minimum"], field["maximum"] = d.min, d.max
			}
			props[d.key] = field
		}
	} else {
		var ids, scopes []string
		for _, c := range p.keys.list {
			ids = append(ids, c.id)
			if !slices.Contains(scopes, c.scope) {
				scopes = append(scopes, c.scope)
			}
		}
		slices.Sort(ids)
		required = append(required, "bindings")
		props["bindings"] = values{"type": "array", "items": values{
			"type": "object", "additionalProperties": false, "required": []string{"command", "keys"},
			"properties": values{
				"command": values{"enum": ids}, "scope": values{"enum": scopes},
				"platform": values{"enum": []string{"windows", "darwin", "linux"}},
				"keys":     values{"type": "array", "uniqueItems": true, "items": values{"type": "string", "minLength": 1}, "description": "One shortcut per string. Separate chord strokes with a space. Use [] to unbind."},
			},
		}}
	}
	return jsonBytes(values{"$schema": "https://json-schema.org/draft/2020-12/schema", "type": "object", "required": required, "additionalProperties": false, "properties": props})
}

func schemaName(i int) string { return strings.TrimSuffix(configNames[i], ".json") + ".schema.json" }

func (p *preferences) writeSchemas() {
	for i := range configNames {
		path := filepath.Join(p.dir, schemaName(i))
		data := p.schema(i)
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := writeAtomic(path, data); err != nil {
			log.Println("preferences schema:", err)
		}
	}
}
