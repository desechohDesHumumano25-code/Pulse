package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed lang/es.json lang/en.json
var translations embed.FS

type language string

const (
	es language = "es"
	en language = "en"
)

func parseLanguage(value string) language {
	if strings.TrimSpace(value) == string(en) {
		return en
	}
	return es
}

func (l language) next() language {
	if l == en {
		return es
	}
	return en
}

var dictionaries = loadDictionaries()

func loadDictionaries() map[language]map[string]string {
	packs := make(map[language]map[string]string, 2)
	for _, l := range []language{es, en} {
		var pack map[string]string
		b, err := translations.ReadFile("lang/" + string(l) + ".json")
		if err == nil && json.Unmarshal(b, &pack) == nil {
			packs[l] = pack
		}
	}
	return packs
}

type localizedAudioDetail string

func audioDetail(s string) any {
	for key, value := range dictionaries[es] {
		if s == value && (strings.HasPrefix(key, "pcm_") || strings.HasPrefix(key, "buffer_") ||
			key == "invalid_path" || key == "media_reader" || key == "event_failed" || key == "padding_invalid" || key == "wait_failed") {
			return localizedAudioDetail(key)
		}
	}
	return s
}

type localizedText struct {
	key  string
	args []any
}

func label(l language, key string) string {
	if value := dictionaries[l][key]; value != "" {
		return value
	}
	return dictionaries[es][key]
}

func (text localizedText) render(l language) string {
	res := label(l, text.key)
	if len(text.args) == 0 || res == "" {
		return res
	}
	for i, a := range text.args {
		if key, ok := a.(localizedAudioDetail); ok {
			args := append([]any(nil), text.args...)
			args[i] = label(l, string(key))
			return fmt.Sprintf(res, args...)
		}
	}
	return fmt.Sprintf(res, text.args...)
}
