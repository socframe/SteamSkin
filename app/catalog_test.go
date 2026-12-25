package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWritePlugin(t *testing.T) {
	root := t.TempDir()
	meta := `{"name":"X","matches":["https://steamcommunity.com/*"],"js":"a.js"}`
	ok := map[string]string{"plugin.json": meta, "a.js": "1"}
	bad := map[string]map[string]string{
		"путь":         {"plugin.json": meta, "../a.js": "1"},
		"слэш":         {"plugin.json": meta, "sub/a.js": "1"},
		"без json":     {"a.js": "1"},
		"нет файла":    {"plugin.json": meta},
		"большой":      {"plugin.json": meta, "a.js": strings.Repeat("x", 2<<20)},
		"нет matches":  {"plugin.json": `{"name":"X"}`},
		"много файлов": {"plugin.json": meta, "a.js": "1", "1": "", "2": "", "3": "", "4": "", "5": "", "6": "", "7": "", "8": "", "9": "", "10": "", "11": ""},
	}
	for name, files := range bad {
		if writePlugin(root, "p", files) == nil {
			t.Errorf("принят пакет: %s", name)
		}
	}
	for _, id := range []string{"..", "a/b", "", ".tmp"} {
		if writePlugin(root, id, ok) == nil {
			t.Errorf("принят id %q", id)
		}
	}
	if err := writePlugin(root, "p", ok); err != nil {
		t.Fatal(err)
	}
	if err := writePlugin(root, "p", ok); err != nil { // обновление поверх
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(root); len(es) != 1 {
		t.Fatalf("остался мусор: %v", es)
	}
	if got := LoadPlugins(root); len(got) != 1 || got[0].Error != "" {
		t.Fatalf("%+v", got)
	}
	if removePlugin(root, "../x") == nil || removePlugin(root, "p") != nil {
		t.Fatal("удаление")
	}
	if _, err := os.Stat(filepath.Join(root, "p")); err == nil {
		t.Fatal("папка осталась")
	}
}
