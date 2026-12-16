// Package thumbs makes small versions of pictures and keeps them on disk.
package thumbs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Cache keeps thumbnails in Dir. Above MaxBytes the ones not seen for longest go first.
type Cache struct {
	Dir      string
	MaxBytes int64

	slots chan struct{} // how many are made at the same time
	huge  sync.Mutex    // very large pictures one by one, they need much memory

	mu   sync.Mutex
	size int64 // -1 until counted
}

func New(dir string, maxBytes int64) *Cache {
	return &Cache{Dir: dir, MaxBytes: maxBytes, slots: make(chan struct{}, 2), size: -1}
}

func (c *Cache) file(path string, info os.FileInfo) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d", path, info.Size(), info.ModTime().UnixNano()))
	key := hex.EncodeToString(sum[:16])
	return filepath.Join(c.Dir, key[:2], key)
}

// Get returns the thumbnail of an open picture, making it when there is none yet.
func (c *Cache) Get(ctx context.Context, path string, src io.ReadSeeker, stat os.FileInfo) ([]byte, error) {
	name := c.file(path, stat)
	if data, ok := c.read(name); ok {
		return data, nil
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if data, ok := c.read(name); ok { // made while waiting
		return data, nil
	}
	cfg, format, orientation, err := info(src)
	if err != nil {
		return nil, err
	}
	if tooLarge(cfg, format) {
		return nil, ErrUnsupported
	}
	if int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
		c.huge.Lock()
		defer c.huge.Unlock()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	data, err := render(src, orientation)
	if err != nil {
		return nil, err
	}
	if err := c.write(name, data); err != nil {
		log.Printf("[thumbs] could not save a thumbnail: %v", err) // still shown
	}
	return data, nil
}

func (c *Cache) read(name string) ([]byte, bool) {
	data, err := os.ReadFile(name)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	// The modification time is when it was last seen, to the day.
	if st, err := os.Stat(name); err == nil && time.Since(st.ModTime()) > 24*time.Hour {
		now := time.Now()
		_ = os.Chtimes(name, now, now)
	}
	return data, true
}

func (c *Cache) write(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(name), "tmp-")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp.Name(), name)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.size >= 0 {
		c.size += int64(len(data))
	}
	if c.size < 0 || c.size > c.MaxBytes {
		c.trim()
	}
	return nil
}

// trim counts what is there and, above the limit, removes down to 90% of it.
func (c *Cache) trim() {
	type entry struct {
		path string
		size int64
		seen time.Time
	}
	var list []entry
	c.size = 0
	_ = filepath.WalkDir(c.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if st, err := d.Info(); err == nil {
			list = append(list, entry{p, st.Size(), st.ModTime()})
			c.size += st.Size()
		}
		return nil
	})
	if c.size <= c.MaxBytes {
		return
	}
	sort.Slice(list, func(i, j int) bool { return list[i].seen.Before(list[j].seen) })
	for _, e := range list {
		if c.size <= c.MaxBytes/10*9 {
			break
		}
		if os.Remove(e.path) == nil {
			c.size -= e.size
		}
	}
}
