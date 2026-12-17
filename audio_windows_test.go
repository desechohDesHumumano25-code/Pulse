package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsABI(t *testing.T) {
	if unsafe.Sizeof(wndClass{}) != 80 || unsafe.Sizeof(msg{}) != 48 || unsafe.Sizeof(ofn{}) != 152 || unsafe.Sizeof(guid{}) != 16 {
		t.Fatalf("ABI: class=%d msg=%d ofn=%d guid=%d", unsafe.Sizeof(wndClass{}), unsafe.Sizeof(msg{}), unsafe.Sizeof(ofn{}), unsafe.Sizeof(guid{}))
	}
	f := pcmFormat()
	if binary.LittleEndian.Uint32(f[4:]) != 48000 || binary.LittleEndian.Uint16(f[12:]) != 4 {
		t.Fatal("PCM format")
	}
}
func testWAV(t *testing.T) string {
	t.Helper()
	n := rate / 4
	data := make([]byte, 44+n*frameBytes)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	f := pcmFormat()
	copy(data[20:], f[:16])
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(n*frameBytes))
	for i := 0; i < n; i++ {
		v := uint16(int16(3500 * math.Sin(2*math.Pi*440*float64(i)/rate)))
		binary.LittleEndian.PutUint16(data[44+i*4:], v)
		binary.LittleEndian.PutUint16(data[46+i*4:], v)
	}
	p := filepath.Join(t.TempDir(), "tone.wav")
	if e := os.WriteFile(p, data, 0600); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestWindowsDecode(t *testing.T) {
	p := testWAV(t)
	s := newSession(p)
	defer s.cancel()
	jobs := make(chan *session, 1)
	go decoderLoop(jobs)
	jobs <- s
	close(jobs)
	deadline := time.After(10 * time.Second)
	for !s.eof.Load() {
		if e := s.err.Load(); e != nil {
			t.Fatal(*e)
		}
		select {
		case <-deadline:
			t.Fatal("decode timeout")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	if n := s.pcm.available(); n != rate/4*frameBytes {
		t.Fatalf("PCM length=%d", n)
	}
	b := make([]byte, rate/4*frameBytes)
	s.pcm.get(b)
	if binary.LittleEndian.Uint16(b[44:]) == 0 {
		t.Fatal("silent test tone")
	}
}

// Explicit opt-in because it plays a short, quiet test tone through default speakers.
func TestWindowsPlayback(t *testing.T) {
	if os.Getenv("PULSE_TEST_AUDIO") != "1" {
		t.Skip("set PULSE_TEST_AUDIO=1 for audible WASAPI test")
	}
	s := newSession(testWAV(t))
	defer s.cancel()
	d, r := make(chan *session, 1), make(chan *session, 1)
	go decoderLoop(d)
	go rendererLoop(r)
	d <- s
	r <- s
	close(d)
	close(r)
	deadline := time.After(15 * time.Second)
	for s.state.Load() != ended {
		if e := s.err.Load(); e != nil {
			t.Fatal(*e)
		}
		select {
		case <-deadline:
			t.Fatal("playback timeout")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	if s.frames.Load() != rate/4 || s.gaps.Load() != 0 {
		t.Fatalf("frames=%d gaps=%d", s.frames.Load(), s.gaps.Load())
	}
	t.Logf("order to Start: %d ms", s.firstMS.Load())
}
