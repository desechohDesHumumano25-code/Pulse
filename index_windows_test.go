package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func loadFrom(t *testing.T, content string) (scanResult, string) {
	t.Helper()
	app.indexPath = filepath.Join(t.TempDir(), "library.json")
	app.indexLocked.Store(false)
	app.scan = make(chan scanResult, 1)
	if content != "-" {
		if e := os.WriteFile(app.indexPath, []byte(content), 0600); e != nil {
			t.Fatal(e)
		}
	}
	loadIndex()
	return <-app.scan, app.indexPath
}

func TestIndexIntactAndMissing(t *testing.T) {
	good, _ := json.Marshal([]track{makeTrack(`C:\Música\uno.mp3`), makeTrack(`C:\dos.flac`)})
	r, p := loadFrom(t, string(good))
	if len(r.tracks) != 2 || r.damaged != "" || r.tracks[0].key == "" {
		t.Fatalf("%+v", r)
	}
	if _, e := os.Stat(p); e != nil {
		t.Fatal("the intact index was moved")
	}
	for _, s := range []string{"-", "null", "[]"} {
		if r, _ := loadFrom(t, s); r.damaged != "" || len(r.tracks) != 0 {
			t.Fatalf("%q %+v", s, r)
		}
	}
}

func TestDamagedIndexIsKept(t *testing.T) {
	for _, c := range []struct {
		text string
		n    int
	}{
		{`[{"path":"C:\\a.mp3","name":"a"},{"path":"C:\\b.mp3","na`, 1},
		{`[{"path":"C:\\a.mp3","name":"a"}`, 1},
		{"\x00\x00\x00\x00", 0}, {"", 0}, {`{"path":1}`, 0},
	} {
		r, p := loadFrom(t, c.text)
		if len(r.tracks) != c.n || r.damaged == "" || r.damaged == p || app.indexLocked.Load() {
			t.Fatalf("%q %+v", c.text, r)
		}
		b, e := os.ReadFile(r.damaged)
		if e != nil || string(b) != c.text {
			t.Fatalf("original lost: %v", e)
		}
	}
}

func TestIndexIsNotOverwrittenIfItCannotBeMoved(t *testing.T) {
	app.indexPath = t.TempDir() // a folder in the place of the file cannot be read
	f, e := os.Create(filepath.Join(app.indexPath, "x"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close() // an open file stops Windows from renaming its folder
	app.indexLocked.Store(false)
	app.scan = make(chan scanResult, 1)
	loadIndex()
	if r := <-app.scan; r.damaged != app.indexPath || !app.indexLocked.Load() {
		t.Fatalf("%+v", r)
	}
	app.indexLocked.Store(false)
}
