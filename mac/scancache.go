package main

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
)

const scanCacheVersion = 1

type cachedClaudeReply struct {
	TS         int64 // UnixMicro UTC
	MsgID      string
	ReqID      string
	Model      string
	Input      int64
	Output     int64
	CacheWrite int64
	CacheRead  int64
	Write1h    int64
	Write5m    int64
}

type cachedClaudeFile struct {
	Size    int64
	ModTime int64 // UnixNano
	Replies []cachedClaudeReply
}

type cachedAgyReply struct {
	Step      int
	CreatedAt string
	TS        int64 // UnixMicro UTC
	Model     string
	Input     int64
	Output    int64
	CacheRead int64
}

type cachedAgyFile struct {
	Size    int64
	ModTime int64 // UnixNano
	Replies []cachedAgyReply
}

type scanCacheData struct {
	Version int
	Claude  map[string]cachedClaudeFile
	Agy     map[string]cachedAgyFile
}

// scanCache avoids re-parsing unchanged transcript files across 5-minute exports.
// Each file's deduplicated replies are keyed by (path, size, modTime) and replayed through the cross-file dedup
// and ledger logic so results match a cold full scan byte-for-byte.
type scanCache struct {
	path       string
	prev       scanCacheData
	next       scanCacheData
	dirty      bool
	claudeHits int
	claudeMiss int
	agyHits    int
	agyMiss    int
}

func loadScanCache(stateDir string) *scanCache {
	c := &scanCache{
		prev: scanCacheData{Claude: map[string]cachedClaudeFile{}, Agy: map[string]cachedAgyFile{}},
		next: scanCacheData{Version: scanCacheVersion, Claude: map[string]cachedClaudeFile{}, Agy: map[string]cachedAgyFile{}},
	}
	if stateDir == "" {
		return c
	}
	c.path = filepath.Join(stateDir, "scan-cache.gob")
	f, err := os.Open(c.path)
	if err != nil {
		return c
	}
	defer f.Close()
	var d scanCacheData
	if err := gob.NewDecoder(f).Decode(&d); err != nil || d.Version != scanCacheVersion {
		return c
	}
	if d.Claude != nil {
		c.prev.Claude = d.Claude
	}
	if d.Agy != nil {
		c.prev.Agy = d.Agy
	}
	return c
}

func (c *scanCache) getClaude(path string, size, modTime int64) ([]cachedClaudeReply, bool) {
	if c == nil {
		return nil, false
	}
	e, ok := c.prev.Claude[path]
	if !ok || e.Size != size || e.ModTime != modTime {
		return nil, false
	}
	c.next.Claude[path] = e
	c.claudeHits++
	return e.Replies, true
}

func (c *scanCache) putClaude(path string, size, modTime int64, replies []cachedClaudeReply) {
	if c == nil {
		return
	}
	c.next.Claude[path] = cachedClaudeFile{Size: size, ModTime: modTime, Replies: replies}
	c.claudeMiss++
	c.dirty = true
}

func (c *scanCache) getAgy(path string, size, modTime int64) ([]cachedAgyReply, bool) {
	if c == nil {
		return nil, false
	}
	e, ok := c.prev.Agy[path]
	if !ok || e.Size != size || e.ModTime != modTime {
		return nil, false
	}
	c.next.Agy[path] = e
	c.agyHits++
	return e.Replies, true
}

func (c *scanCache) putAgy(path string, size, modTime int64, replies []cachedAgyReply) {
	if c == nil {
		return
	}
	c.next.Agy[path] = cachedAgyFile{Size: size, ModTime: modTime, Replies: replies}
	c.agyMiss++
	c.dirty = true
}

func (c *scanCache) save() {
	if c == nil || c.path == "" {
		return
	}
	if len(c.prev.Claude) != len(c.next.Claude) || len(c.prev.Agy) != len(c.next.Agy) {
		c.dirty = true
	}
	if !c.dirty {
		return
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(c.next); err != nil {
		return
	}
	if os.WriteFile(c.path+".tmp", buf.Bytes(), 0o644) == nil {
		os.Rename(c.path+".tmp", c.path)
	}
}
