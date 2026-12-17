package main

import "testing"

func TestThemeDefaultsAndToggles(t *testing.T) {
	for raw, want := range map[string]themeName{"": light, "claro": light, "broken": light, "  oscuro\r\n": dark} {
		got := parseTheme(raw)
		if got != want || got.next() == got || got.next().next() != got {
			t.Errorf("theme %q: got %q, want %q", raw, got, want)
		}
	}
}
