package main

import "strings"

type themeName string

const (
	light themeName = "claro"
	dark  themeName = "oscuro"
)

func parseTheme(s string) themeName {
	if strings.TrimSpace(s) == string(dark) {
		return dark
	}
	return light
}

func (t themeName) next() themeName {
	if t == dark {
		return light
	}
	return dark
}
