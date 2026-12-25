package main

import (
	"bytes"
	"slices"
)

// Темы лаунчера. Пустая строка — тема по умолчанию (голубо-белая).
var launcherThemes = []string{"blue", "orange", "orange-black", "mono", "green", "pink", "violet-black", "blue-black"}

func validTheme(t string) bool { return t == "" || slices.Contains(launcherThemes, t) }

// themedHTML подставляет выбранную тему сразу в страницу, чтобы не было вспышки другого цвета.
func themedHTML(page []byte, theme string) []byte {
	if theme == "" || !validTheme(theme) {
		return page
	}
	return bytes.Replace(page, []byte(`data-theme="blue"`), []byte(`data-theme="`+theme+`"`), 1)
}
