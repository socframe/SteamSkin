package main

import (
	"strings"
	"testing"
)

func TestFontCSS(t *testing.T) {
	if fontCSS("") != "" {
		t.Error("пустое имя должно убирать шрифт")
	}
	css := fontCSS("georgia")
	if !strings.Contains(css, `"Georgia", serif`) || !strings.Contains(css, "!important") {
		t.Errorf("%q", css)
	}
	if !strings.Contains(fontCSS("Мой Шрифт 2"), `"Мой Шрифт 2", sans-serif`) {
		t.Error("свой шрифт не принят")
	}
	for _, bad := range []string{`A"};body{display:none}`, "a;b", "x{", "<script>", " lead", "очень длинное название шрифта которое не помещается в сорок знаков"} {
		if validFont(bad) || fontCSS(bad) != "" {
			t.Errorf("принято %q", bad)
		}
	}
}
