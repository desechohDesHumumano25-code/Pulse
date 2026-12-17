package main

import (
	"strings"
	"testing"
)

func TestLanguagePacks(t *testing.T) {
	a, b := dictionaries[es], dictionaries[en]
	if len(a) < 30 || len(a) != len(b) {
		t.Fatalf("pack coverage: %d ES, %d EN", len(a), len(b))
	}
	for k, v := range a {
		if strings.TrimSpace(v) == "" || strings.TrimSpace(b[k]) == "" {
			t.Errorf("missing text: %s", k)
		}
		if strings.Count(v, "%") != strings.Count(b[k], "%") {
			t.Errorf("placeholder mismatch: %s", k)
		}
	}
	if label(language("unknown"), "ready") != "Listo" {
		t.Fatal("invalid locale did not fall back to Spanish")
	}
}

func TestLanguageSelection(t *testing.T) {
	if parseLanguage("") != es || parseLanguage("fr") != es || parseLanguage("en\n") != en || es.next() != en || en.next() != es {
		t.Fatal("invalid default, restore, or toggle")
	}
}

func TestPlaybackTextRerendersWithoutChangingArguments(t *testing.T) {
	m := localizedText{"playing", []any{"Pista 100%.wav"}}
	if m.render(es) != "Reproduciendo: Pista 100%.wav" || m.render(en) != "Playing: Pista 100%.wav" {
		t.Fatal("filename was lost or modified")
	}
	m = localizedText{"pcm", []any{1, 2, 3, 4}}
	if s := m.render(en); !strings.Contains(s, "01:02") || strings.Contains(s, "%!") {
		t.Fatal(s)
	}
	m = localizedText{"error", []any{audioDetail("PCM entero no disponible")}}
	if m.render(en) != "Error: integer PCM unavailable" {
		t.Fatal(m.render(en))
	}
	m = localizedText{"error", []any{audioDetail("HRESULT 0x80000102")}}
	if m.render(en) != "Error: HRESULT 0x80000102" {
		t.Fatal("native diagnostic not preserved")
	}
}
