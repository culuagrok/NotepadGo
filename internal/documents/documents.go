// Package documents connects the mobile editor to system document providers.
// A token is a capability held by the current native process. It must never
// be persisted in a backup or reconstructed from a note's title.
package documents

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/egoist/mygo"
)

var plugin = mygo.Native("notepadDocuments")

type Document struct {
	Name  string  `json:"name"`
	Data  []byte  `json:"data"`
	Text  *string `json:"text"` // Shared text, with no backing file.
	Token string  `json:"token"`
}

func OnPending(fn func()) {
	plugin.On("pending", func([]byte) { fn() })
}

func ShareInbox() (string, error) {
	var path string
	err := plugin.Call(context.Background(), "inbox", nil, &path)
	return path, err
}

// Read returns nil on picker cancellation or an empty native intent queue.
func Read(method, path string) (*Document, error) {
	var doc *Document
	err := plugin.Call(context.Background(), method, map[string]string{"path": path}, &doc)
	return doc, err
}

func Digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func Save(token, digest string, data []byte) error {
	if token == "" || digest == "" {
		return fmt.Errorf("reopen the original file to save changes")
	}
	if len(data) > 4<<20 {
		return fmt.Errorf("file exceeds 4 MiB")
	}
	if data == nil {
		data = []byte{} // The bridge expects base64, even for an empty file.
	}
	return plugin.Call(context.Background(), "save", map[string]any{
		"token": token, "sha256": digest, "data": data,
	}, nil)
}
