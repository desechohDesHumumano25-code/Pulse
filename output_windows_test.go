package main

import (
	"errors"
	"fmt"
	"testing"
	"time"
	"unsafe"
)

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timeout: " + what)
		}
	}
}

func TestLostOutputPausesAndResumes(t *testing.T) {
	gone := hresultError{"Consultar salida", 0x88890004}
	missing := hresultError{"Dispositivo predeterminado", 0x80070490}
	answers := []struct {
		opened bool
		err    error
	}{{true, gone}, {false, missing}, {true, nil}}
	s, calls, done := newSession("x.wav"), 0, make(chan error, 1)
	defer s.cancel()
	go func() {
		done <- renderWith(s, func(*session) (bool, error) { a := answers[calls]; calls++; return a.opened, a.err })
	}()
	for i := 1; i <= 2; i++ {
		waitFor(t, "pause", func() bool { return s.lost.Load() && s.state.Load() == paused })
		time.Sleep(60 * time.Millisecond)
		if calls != i {
			t.Fatalf("resumed without being asked: %d", calls)
		}
		s.lost.Store(false)
		s.paused.Store(false)
	}
	if e := <-done; e != nil || calls != 3 || s.err.Load() != nil {
		t.Fatal(e, calls)
	}
}

func TestOutputErrorsStillReported(t *testing.T) {
	for _, c := range []struct {
		opened bool
		err    error
	}{{false, hresultError{"Dispositivo predeterminado", 0x80070490}}, {true, errors.New("padding WASAPI inválido")}} {
		s := newSession("x.wav")
		if e := renderWith(s, func(*session) (bool, error) { return c.opened, c.err }); e != c.err {
			t.Fatal(e)
		}
	}
	s := newSession("x.wav")
	done := make(chan error, 1)
	go func() {
		done <- renderWith(s, func(*session) (bool, error) { return true, hresultError{"", 0x88890004} })
	}()
	waitFor(t, "pause", s.lost.Load)
	s.cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stop did not end a lost session")
	}
	if deviceLost(nil) || !deviceLost(fmt.Errorf("x: %w", hresultError{"", 0x88890026})) {
		t.Fatal("wrong classification")
	}
}

func TestLimitIsAnnounced(t *testing.T) {
	defer func() { app.truncated, locale = false, es }()
	app.truncated, locale = true, en
	if s := searchText(); s != "Showing the first 2000. Type more to narrow down:" {
		t.Fatal(s)
	}
	app.truncated = false
	if searchText() != tr("search") {
		t.Fatal("normal label lost")
	}
}

func TestInterfaceFontKeepsItsSizeAt100(t *testing.T) {
	stock, _, _ := getStock.Call(17)
	var f logFont
	n, _, _ := getObject.Call(stock, unsafe.Sizeof(f), uintptr(unsafe.Pointer(&f)))
	if n != 92 || f.Height != -11 {
		t.Fatalf("size=%d height=%d", n, f.Height)
	}
	defer func() { dpi = 96 }()
	dpi = 144
	if px(780) != 1170 || px(11) != 17 {
		t.Fatal(px(780), px(11))
	}
}
