package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// While Explorer makes, renames or trashes an entry, no window opens a file
// or a folder there, and nothing else is done there: what was found not to
// be in use stays so until the end. An operation claims its paths on the main
// thread, before it asks which are in use (pathUses). What a window opens
// meanwhile waits for it (waits), and a save to a new place claims that.

// claims are the paths being worked on, of every window.
type claims struct {
	mu        sync.Mutex
	list      []*claim
	completed uint64 // Explorer operations finished, including while a read was in flight
}

func (l *claims) version() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.completed
}

// claim is the paths of one operation or save, until release.
type claim struct {
	ref     entryRef    // the entry renamed or trashed; without its info, none
	to      string      // the path made or written, "" for none
	in      fs.FileInfo // the folder of to; nil for a save
	save    bool        // a tab is saved there
	set     *claims
	waiting []func()
}

var errClaimed = errors.New("NotepadGo is still saving, renaming or moving something there. Try again in a moment")

// add makes c hold its paths until release. It is only good once clear of
// others, the claims before it.
func (l *claims) add(c *claim) (others []*claim) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c.set = l
	others = slices.Clone(l.list)
	l.list = append(l.list, c)
	return others
}

// release ends the claim, on any goroutine, and lets go on what waited.
func (c *claim) release() {
	c.set.mu.Lock()
	c.set.list = slices.DeleteFunc(c.set.list, func(o *claim) bool { return o == c })
	if !c.save {
		c.set.completed++
	}
	waiting := c.waiting
	c.waiting = nil
	c.set.mu.Unlock()
	for _, run := range waiting {
		run()
	}
}

// retryRead covers both an operation still under way and one that finished
// between reading a file or folder and applying the result on the main thread.
// Check the version last, in case the operation just left the list.
func (g *group) retryRead(path string, before uint64, again func()) bool {
	if g.waits(path, again) {
		return true
	}
	if before != g.claims.version() {
		again()
		return true
	}
	return false
}

// holds reports whether path is claimed by c, or below what is, by whatever
// name. It looks at path alone on disk, not at what is claimed: that may be on
// a drive that is gone, for which nothing else has to wait.
func (c *claim) holds(path string) bool {
	if c.ref.info != nil && c.ref.holds(path) || c.to != "" && within(c.to, path) {
		return true
	}
	// Once the source disappears, compare its name and parent as well.
	// Renames stay in one directory, so both names share the same parent.
	parent := c.in
	source, target := "", ""
	if len(c.ref.above) > 0 {
		parent = c.ref.above[0].info
		source = pathKey(filepath.Base(c.ref.path))
	}
	if parent == nil {
		return false
	}
	if c.to != "" {
		target = pathKey(filepath.Base(c.to))
	}
	for _, p := range []string{filepath.Clean(path), resolved(path)} {
		for dir := filepath.Dir(p); dir != p; p, dir = dir, filepath.Dir(dir) {
			if name := pathKey(filepath.Base(p)); name != source && name != target {
				continue
			}
			if info, err := os.Stat(dir); err == nil && os.SameFile(info, parent) {
				return true
			}
		}
	}
	return false
}

func (c *claim) paths() []string {
	var out []string
	if c.ref.info != nil {
		out = append(out, c.ref.path)
	}
	if c.to != "" {
		out = append(out, c.to)
	}
	return out
}

// clear fails when c and one of others are in each other's way. Two saves
// are not: they sort that out as they always did.
func (c *claim) clear(others []*claim) error {
	for _, o := range others {
		if c.save && o.save {
			continue
		}
		if slices.ContainsFunc(o.paths(), c.holds) || slices.ContainsFunc(c.paths(), o.holds) {
			return errClaimed
		}
	}
	return nil
}

// waits reports whether an operation works on path: what is about to open it
// leaves it, and again runs once that ended, on any goroutine. Main thread
// only.
func (g *group) waits(path string, again func()) bool {
	l := &g.claims
	l.mu.Lock()
	list := slices.Clone(l.list)
	l.mu.Unlock()
	for _, c := range list {
		if c.save || !c.holds(path) {
			continue
		}
		l.mu.Lock()
		on := slices.Contains(l.list, c)
		if on {
			c.waiting = append(c.waiting, again)
		}
		l.mu.Unlock()
		if !on {
			again() // it ended just now: what was read of path may be old
		}
		return true
	}
	return false
}
