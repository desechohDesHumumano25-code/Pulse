package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"testing"
)

func TestRingWrapAndAlignment(t *testing.T) {
	r := newRing(16)
	a := []byte("abcdefghijklmnop")
	if n := r.put(a); n != 16 {
		t.Fatal(n)
	}
	if n := r.put(a); n != 0 {
		t.Fatal(n)
	}
	b := make([]byte, 8)
	if n := r.get(b); n != 8 || string(b) != "abcdefgh" {
		t.Fatal(n, string(b))
	}
	if n := r.put([]byte("qrstuvwx!")); n != 8 {
		t.Fatal(n)
	}
	c := make([]byte, 20)
	if n := r.get(c); n != 16 || string(c[:16]) != "ijklmnopqrstuvwx" {
		t.Fatal(n, string(c))
	}
	if r.available() != 0 {
		t.Fatal("not empty")
	}
}
func TestRingConcurrent(t *testing.T) {
	r := newRing(4096)
	const frames = 250000
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		b := make([]byte, 4)
		for i := 0; i < frames; i++ {
			binary.LittleEndian.PutUint32(b, uint32(i))
			for r.put(b) == 0 {
				runtime.Gosched()
			}
		}
	}()
	b := make([]byte, 4)
	for i := 0; i < frames; i++ {
		for r.get(b) == 0 {
			runtime.Gosched()
		}
		if n := binary.LittleEndian.Uint32(b); n != uint32(i) {
			t.Errorf("frame %d != %d", n, i)
		}
	}
	wg.Wait()
	if r.available() != 0 {
		t.Error("not empty")
	}
}
func TestSearch(t *testing.T) {
	ts := []track{makeTrack("/music/Red Alert/Hell March.mp3"), makeTrack("/music/Blue/Other.wav"), makeTrack("/music/Red Alert/Grinder.flac")}
	if x := searchTracks(ts, "RED march", 10); len(x) != 1 || x[0] != 0 {
		t.Fatal(x)
	}
	if x := searchTracks(ts, "red", 1); len(x) != 1 {
		t.Fatal(x)
	}
	if len(searchTracks(ts, "not found", 10)) != 0 || len(searchTracks(ts, "", 0)) != 0 {
		t.Fatal("wrong results")
	}
	if !supported("TEST.FLAC") || supported("test.exe") {
		t.Fatal("format filtering")
	}
}
func TestLatestJob(t *testing.T) {
	ch := make(chan *session, 1)
	a, b := newSession("a"), newSession("b")
	defer a.cancel()
	defer b.cancel()
	submit(ch, a)
	submit(ch, b)
	if !a.canceled() || <-ch != b {
		t.Fatal("latest job lost")
	}
}
func TestFailureSticky(t *testing.T) {
	s := newSession("a")
	s.fail(errors.New("first"))
	s.transition(playing)
	s.fail(errors.New("second"))
	if s.state.Load() != failed || *s.err.Load() != "first" || !s.canceled() {
		t.Fatal("failure overwritten")
	}
}
func TestRingBlockIntegrity(t *testing.T) {
	r := newRing(64)
	p := bytes.Repeat([]byte{1, 2, 3, 4}, 16)
	for i := 0; i < 10000; i++ {
		if r.put(p) != len(p) {
			t.Fatal("put")
		}
		b := make([]byte, len(p))
		if r.get(b) != len(p) || !bytes.Equal(p, b) {
			t.Fatal("get")
		}
	}
}
func BenchmarkSearch100k(b *testing.B) {
	ts := make([]track, 100000)
	for i := range ts {
		ts[i] = makeTrack(fmt.Sprintf("/music/artist/track%06d.mp3", i))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		searchTracks(ts, "track099999", 2000)
	}
}
func BenchmarkRing(b *testing.B) {
	r := newRing(960000)
	p := make([]byte, 3840)
	q := make([]byte, 3840)
	b.ReportAllocs()
	b.SetBytes(int64(len(p)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.put(p)
		r.get(q)
	}
}
