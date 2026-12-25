package main

import (
	"strings"
	"testing"
)

func TestThemes(t *testing.T) {
	if !validTheme("") || !validTheme("orange-black") || validTheme("x\"><script>") || validTheme("Blue") {
		t.Fatal("проверка тем")
	}
	page := []byte(`<html lang="ru" data-theme="blue">`)
	if got := string(themedHTML(page, "mono")); !strings.Contains(got, `data-theme="mono"`) {
		t.Errorf("%s", got)
	}
	if got := string(themedHTML(page, "evil")); !strings.Contains(got, `data-theme="blue"`) {
		t.Errorf("неизвестная тема принята: %s", got)
	}
}
