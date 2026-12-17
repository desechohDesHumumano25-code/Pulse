package main

import (
	"os"
	"path/filepath"
)

var locale = es
var languagePath string

var buttonLabels = []struct {
	id  int
	key string
}{
	{idOpen, "open"}, {idAdd, "add"}, {idPlay, "play"}, {idPause, "pause"}, {idStop, "stop"}, {idPrev, "prev"}, {idNext, "next"},
}

func tr(key string) string { return label(locale, key) }

func initLanguage(path string) {
	languagePath = path
	locale = es
	if b, err := os.ReadFile(path); err == nil {
		locale = parseLanguage(string(b))
	}
}

func toggleLanguage() {
	locale = locale.next()
	set(app.hwnd, tr("title"))
	set(app.searchLabel, tr("search"))
	set(app.folderLabel, tr("folder"))
	set(app.buttons[idTheme], themeLabel())
	set(app.buttons[idLanguage], tr("lang"))
	for _, b := range buttonLabels {
		set(app.buttons[b.id], tr(b.key))
	}
	drawStatus()
	drawInfo()
	redrawWindow.Call(app.hwnd, 0, 0, 0x0085)
	err := os.MkdirAll(filepath.Dir(languagePath), 0700)
	if err == nil {
		err = os.WriteFile(languagePath, []byte(locale), 0600)
	}
	if err != nil {
		status("lang_save")
	}
}
