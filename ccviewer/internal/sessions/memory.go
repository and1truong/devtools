package sessions

import (
	"errors"
	"slices"
	"sync"

	"ccviewer/internal/transcript"
)

// keptSessions is how many parsed sessions stay in memory.
const keptSessions = 4

// fileKey is the state of a session's files: the session file and its
// sub-agent files.
type fileKey struct {
	size  int64
	mtime int64 // ns
	sub   string
}

// loadCache keeps the sessions opened last, so that the calls one screen makes
// parse a transcript once. What it returns is shared and must not be changed.
type loadCache struct {
	mu    sync.Mutex
	items []*loadedSession // the one used last comes first
}

type loadedSession struct {
	path string
	key  fileKey
	done chan struct{} // closed once the fields below are set
	s    *transcript.Session
	err  error
}

// get returns the session at path as of key, calling load unless it is kept or
// already being loaded.
func (c *loadCache) get(path string, key fileKey, load func() (*transcript.Session, error)) (*transcript.Session, error) {
	c.mu.Lock()
	if i := slices.IndexFunc(c.items, func(it *loadedSession) bool { return it.path == path && it.key == key }); i >= 0 {
		item := c.items[i]
		c.items = slices.Insert(slices.Delete(c.items, i, i+1), 0, item)
		c.mu.Unlock()
		<-item.done
		return item.s, item.err
	}
	item := &loadedSession{path: path, key: key, done: make(chan struct{})}
	c.items = slices.DeleteFunc(c.items, func(it *loadedSession) bool { return it.path == path })
	c.items = slices.Insert(c.items, 0, item)
	if len(c.items) > keptSessions {
		c.items = slices.Delete(c.items, keptSessions, len(c.items))
	}
	c.mu.Unlock()

	// Deferred, so that those waiting are released even if load panics.
	defer func() {
		if item.s == nil {
			if item.err == nil {
				item.err = errors.New("cannot read the session")
			}
			c.mu.Lock()
			c.items = slices.DeleteFunc(c.items, func(it *loadedSession) bool { return it == item })
			c.mu.Unlock()
		}
		close(item.done)
	}()
	item.s, item.err = load()
	return item.s, item.err
}

// forget drops what is kept for path.
func (c *loadCache) forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = slices.DeleteFunc(c.items, func(it *loadedSession) bool { return it.path == path })
}
