package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const rate = 48000
const frameBytes = 4
const bytesPerSecond = rate * frameBytes

// Exactly one producer and one consumer. Publish bytes only after copying.
// The indices are monotonically increasing; all transfers are frame aligned.
type ring struct {
	data    []byte
	read    atomic.Uint64
	written atomic.Uint64
}

func newRing(n int) *ring {
	if n < frameBytes || n%frameBytes != 0 {
		panic("unaligned ring")
	}
	return &ring{data: make([]byte, n)}
}
func (r *ring) available() int { a := r.read.Load(); b := r.written.Load(); return int(b - a) }
func (r *ring) put(p []byte) int {
	w := r.written.Load()
	a := r.read.Load()
	n := min(len(p), len(r.data)-int(w-a))
	n -= n % frameBytes
	i := int(w % uint64(len(r.data)))
	k := copy(r.data[i:], p[:n])
	copy(r.data, p[k:n])
	r.written.Store(w + uint64(n))
	return n
}
func (r *ring) get(p []byte) int {
	a := r.read.Load()
	w := r.written.Load()
	n := min(len(p), int(w-a))
	n -= n % frameBytes
	i := int(a % uint64(len(r.data)))
	k := copy(p[:n], r.data[i:])
	copy(p[k:n], r.data)
	r.read.Store(a + uint64(n))
	return n
}

type track struct {
	Path string `json:"path"`
	Name string `json:"name"`
	key  string
}

// parseIndex returns every readable entry, plus an error if the file is damaged.
func parseIndex(b []byte) ([]track, error) {
	var ts []track
	d := json.NewDecoder(bytes.NewReader(b))
	t, e := d.Token()
	if e != nil {
		return nil, fmt.Errorf("library index: %w", e)
	}
	if t == nil {
		return nil, nil
	}
	if t != json.Delim('[') {
		return nil, errors.New("library index: not a list")
	}
	for d.More() {
		var x track
		if e = d.Decode(&x); e != nil {
			return ts, e
		}
		if x.Path != "" {
			ts = append(ts, makeTrack(x.Path))
		}
	}
	_, e = d.Token()
	return ts, e
}

// setAside renames a damaged index and never replaces an earlier copy.
func setAside(p string, now time.Time) (string, error) {
	base := strings.TrimSuffix(p, filepath.Ext(p)) + ".damaged-" + now.Format("20060102-150405")
	for i := 1; i < 100; i++ {
		dst := base + filepath.Ext(p)
		if i > 1 {
			dst = fmt.Sprintf("%s-%d%s", base, i, filepath.Ext(p))
		}
		if _, e := os.Lstat(dst); os.IsNotExist(e) {
			return dst, os.Rename(p, dst)
		}
	}
	return "", errors.New("library index: too many copies")
}

func makeTrack(p string) track {
	n := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	return track{p, n, strings.ToLower(n + " " + p)}
}
func searchTracks(ts []track, q string, limit int) []int {
	if limit <= 0 {
		return nil
	}
	terms := strings.Fields(strings.ToLower(q))
	out := make([]int, 0, min(limit, len(ts)))
	for i, t := range ts {
		k := t.key
		if k == "" {
			k = strings.ToLower(t.Name + " " + t.Path)
		}
		match := true
		for _, s := range terms {
			if !strings.Contains(k, s) {
				match = false
				break
			}
		}
		if match {
			out = append(out, i)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}
func supported(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".mp3", ".wav", ".flac", ".m4a", ".aac", ".wma", ".aiff", ".aif":
		return true
	}
	return false
}

type session struct {
	path    string
	ctx     context.Context
	cancel  context.CancelFunc
	pcm     *ring
	eof     atomic.Bool
	paused  atomic.Bool
	lost    atomic.Bool
	state   atomic.Int32
	frames  atomic.Uint64
	gaps    atomic.Uint64
	err     atomic.Pointer[string]
	firstMS atomic.Int64
	created time.Time
}

const (
	loading int32 = iota
	playing
	paused
	ended
	failed
	stopped
)

func newSession(path string) *session {
	ctx, cancel := context.WithCancel(context.Background())
	return &session{path: path, ctx: ctx, cancel: cancel, pcm: newRing(5 * bytesPerSecond), created: time.Now()}
}
func (s *session) fail(e error) {
	msg := e.Error()
	if s.err.CompareAndSwap(nil, &msg) {
		s.state.Store(failed)
		s.cancel()
	}
}
func (s *session) canceled() bool { return s.ctx.Err() != nil }

// Only the GUI sends jobs; an obsolete queued job is explicitly cancelled.
func submit(ch chan *session, s *session) {
	select {
	case ch <- s:
		return
	default:
	}
	select {
	case old := <-ch:
		old.cancel()
	default:
	}
	ch <- s
}

func (s *session) transition(next int32) {
	for {
		old := s.state.Load()
		if old == failed || old == stopped || s.canceled() {
			return
		}
		if s.state.CompareAndSwap(old, next) {
			return
		}
	}
}
