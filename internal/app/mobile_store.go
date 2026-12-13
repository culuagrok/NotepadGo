package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"notepad/internal/textfile"
)

// Mobile notes outlive their editors. The index commits references to
// immutable UTF-8 bodies. A rename, pin or caret move only rewrites the index.
type mobileRecord struct {
	ID, Body, Name                string
	Encoding, EOL                 string
	Modified                      time.Time
	Pinned, Trash, Paper, Preview bool
	Anchor, Head                  int
	Scroll                        float64
	Text                          string `json:"-"`
}

type mobileSnapshot struct {
	Version int
	Active  string
	Notes   []mobileRecord
}

type mobileStore struct {
	dir     string
	mu      sync.Mutex
	written uint64
	bodies  map[string]bool
}

func validMobileID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 16 && err == nil
}

// Never replace a library that couldn't be read with a fresh, empty one.
func (s *mobileStore) load() (mobileSnapshot, error) {
	var data mobileSnapshot
	b, err := os.ReadFile(filepath.Join(s.dir, "index.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return mobileSnapshot{Version: 1}, nil
	}
	if err != nil {
		return data, err
	}
	if err = json.Unmarshal(b, &data); err != nil {
		return data, err
	}
	if data.Version != 1 {
		return data, fmt.Errorf("unknown notes format %d", data.Version)
	}
	ids := map[string]bool{}
	s.bodies = map[string]bool{}
	for i := range data.Notes {
		n := &data.Notes[i]
		if !validMobileID(n.ID) || ids[n.ID] || !validMobileID(n.Body) || s.bodies[n.Body] ||
			textfile.EncodingByID(n.Encoding).ID != n.Encoding || textfile.LineEndingByID(n.EOL).ID != n.EOL {
			return data, errors.New("invalid note index")
		}
		ids[n.ID], s.bodies[n.Body] = true, true
		b, err = os.ReadFile(filepath.Join(s.dir, n.Body+".txt"))
		if err != nil {
			return data, err
		}
		n.Text = string(b)
	}
	return data, nil
}

func (s *mobileStore) write(name string, data []byte) error {
	tmp, err := os.CreateTemp(s.dir, ".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(s.dir, name))
}

func (s *mobileStore) save(seq uint64, data mobileSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq <= s.written {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	// A failed index commit must leave the last library intact, without
	// accumulating orphaned text on each retry when space is tight.
	var staged []string
	defer func() {
		for _, path := range staged {
			os.Remove(path)
		}
	}()
	next := map[string]bool{}
	for _, n := range data.Notes {
		next[n.Body] = true
		if !s.bodies[n.Body] {
			if err := s.write(n.Body+".txt", []byte(n.Text)); err != nil {
				return err
			}
			staged = append(staged, filepath.Join(s.dir, n.Body+".txt"))
		}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err = s.write("index.json", b); err != nil {
		return err
	}
	staged = nil
	s.written = seq
	for id := range s.bodies {
		if !next[id] {
			os.Remove(filepath.Join(s.dir, id+".txt"))
		}
	}
	s.bodies = next
	return nil
}
