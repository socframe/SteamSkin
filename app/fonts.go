package main

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed font.js
var fontJS string

// Font — шрифт из каталога. Все они входят в состав Windows или Microsoft Office,
// поэтому ничего скачивать не нужно.
type Font struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"` // sans, serif, mono, fun
	Generic string `json:"generic"`
}

var fontCatalog = []Font{
	{"Segoe UI", "sans", "sans-serif"}, {"Calibri", "sans", "sans-serif"}, {"Arial", "sans", "sans-serif"},
	{"Verdana", "sans", "sans-serif"}, {"Tahoma", "sans", "sans-serif"}, {"Trebuchet MS", "sans", "sans-serif"},
	{"Candara", "sans", "sans-serif"}, {"Corbel", "sans", "sans-serif"}, {"Bahnschrift", "sans", "sans-serif"},
	{"Georgia", "serif", "serif"}, {"Times New Roman", "serif", "serif"}, {"Cambria", "serif", "serif"},
	{"Constantia", "serif", "serif"}, {"Palatino Linotype", "serif", "serif"}, {"Book Antiqua", "serif", "serif"},
	{"Consolas", "mono", "monospace"}, {"Courier New", "mono", "monospace"}, {"Lucida Console", "mono", "monospace"},
	{"Comic Sans MS", "fun", "cursive"}, {"Impact", "fun", "sans-serif"}, {"Segoe Print", "fun", "cursive"},
	{"Ink Free", "fun", "cursive"}, {"Segoe Script", "fun", "cursive"}, {"Gabriola", "fun", "serif"},
}

// Имя своего шрифта: буквы, цифры, пробел и несколько знаков. Кавычек и скобок CSS нет.
var fontNameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,39}$`)

func validFont(name string) bool { return name == "" || fontNameRe.MatchString(name) }

// fontCSS возвращает CSS для выбранного шрифта или "" если шрифт не выбран.
func fontCSS(name string) string {
	if name == "" || !fontNameRe.MatchString(name) {
		return ""
	}
	generic := "sans-serif"
	for _, f := range fontCatalog {
		if strings.EqualFold(f.Name, name) {
			name, generic = f.Name, f.Generic
		}
	}
	stack := `"` + name + `", ` + generic
	// Значки и код не трогаем, иначе пропадут иконки.
	return "html body, html body *:not(i):not(code):not(pre):not(kbd):not(samp):not(svg):not(svg *)" +
		`:not([class*="icon" i]):not([class*="glyph" i]):not([class*="fa-" i]):not([class*="symbol" i])` +
		"{font-family:" + stack + " !important}"
}
