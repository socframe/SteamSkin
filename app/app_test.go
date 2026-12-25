package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := map[string]pageKind{
		"https://steamcommunity.com/id/someone/":                pageCommunity,
		"https://steamcommunity.com/profiles/76561198000000001": pageCommunity,
		"https://store.steampowered.com/app/10/":                pageStore,
		"about:blank?createflags=274&minwidth=1010":             pageClient,
		"about:blank?browserviewpopup=1&requestid=1":            pageClient,
		"about:blank":                                           pageNone,
		"about:blank?x=createflags":                             pageNone,
		"https://steamloopback.host/index.html":                 pagePlugins,
		"https://steamcommunity.com/market/listings/1/x":        pageNone,
		"https://steamcommunity.com/id/someone/inventory/":      pageNone,
		"https://steamcommunity.com/tradeoffer/new/":            pageNone,
		"https://steamcommunity.com/Login/home/":                pageNone,
		"https://steamcommunity.com/%6darket/":                  pageNone,
		"https://store.steampowered.com/checkout/":              pageNone,
		"https://store.steampowered.com/join":                   pageNone,
		"https://checkout.steampowered.com/":                    pageNone,
		"https://login.steampowered.com/":                       pageNone,
		"http://steamcommunity.com/id/x":                        pageNone,
		"https://steamcommunity.com.evil.example/id/x":          pageNone,
		"https://evil.example/?https://steamcommunity.com/id/x": pageNone,
		"https://steamcommunity.com@evil.example/":              pageNone,
	}
	for u, want := range cases {
		if got := classify(u); got != want {
			t.Errorf("%s: %v, нужно %v", u, got, want)
		}
	}
}

func TestPluginsAndGlob(t *testing.T) {
	if !glob("https://steamcommunity.com/*", "https://steamcommunity.com/id/x") ||
		glob("https://steamcommunity.com/*", "https://store.steampowered.com/") ||
		!glob("*steam*/id/*", "https://steamcommunity.com/id/x") || glob("a*a", "a") {
		t.Fatal("glob")
	}
	root := t.TempDir()
	write := func(dir, name, body string) {
		os.MkdirAll(filepath.Join(root, dir), 0o700)
		os.WriteFile(filepath.Join(root, dir, name), []byte(body), 0o600)
	}
	write("bad", "plugin.json", `{"matches":["*"],"js":"../secret.js"}`)
	write("bom", "plugin.json", "\ufeff"+`{"name":"B","matches":["*"],"css":"a.css"}`)
	write("bom", "a.css", "x{}")
	got := LoadPlugins(root)
	if len(got) != 2 || got[0].Error == "" || got[1].Error != "" || got[1].css != "x{}" {
		t.Fatalf("%+v", got)
	}
}

func TestAPIAddressAndImages(t *testing.T) {
	for _, bad := range []string{"http://example.com", "ftp://x", "https://u:p@x.com", "https://x.com?a=1"} {
		if _, err := normalizeAPI(bad); err == nil {
			t.Error("принят", bad)
		}
	}
	if checkImage("frame", []byte("<svg onload=alert(1)>")) == nil {
		t.Error("принят svg")
	}
	if checkImage("frame", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 2<<20)...)) == nil {
		t.Error("принят большой файл")
	}
}

func TestUIProtection(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := NewCloud(s)
	a := &App{store: s, cloud: c, engine: NewEngine(s, c), port: 5555, key: "secret"}
	h := a.Handler()
	do := func(method, url, host, key, body string) int {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Host = host
		r.Header.Set("X-Key", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	ok := "127.0.0.1:5555"
	check := func(got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("код %d, нужно %d", got, want)
		}
	}
	check(do("GET", "/api/state", ok, "secret", ""), http.StatusOK)
	check(do("GET", "/api/state", ok, "", ""), http.StatusForbidden)
	check(do("GET", "/api/state", "evil.example:5555", "secret", ""), http.StatusForbidden)
	// Чужой токен без ожидаемого state не принимается.
	check(do("GET", "/auth/callback?state=&token=v1.76561198000000001.1.x", ok, "", ""), 400)
	check(do("POST", "/api/settings", ok, "secret", `{"nameColor":"red;}body{display:none"}`), 400)
	a.state = "abc"
	check(do("GET", "/auth/callback?state=abc&token=v1.76561198000000001.1.x", ok, "", ""), 200)
	if s.Get().SteamID != "76561198000000001" {
		t.Error("вход не сохранён")
	}
	check(do("POST", "/api/settings", ok, "secret", `{"apiUrl":"https://other.example"}`), 200)
	if s.Get().Token != "" {
		t.Error("токен должен сбрасываться при смене сервера")
	}
}

func TestInstallAndUninstall(t *testing.T) {
	root := t.TempDir()
	s, err := OpenStore(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	steam := filepath.Join(root, "Steam")
	os.MkdirAll(steam, 0o700)
	self, target := filepath.Join(root, "dl.exe"), filepath.Join(root, "app", "SteamSkin.exe")
	os.WriteFile(self, []byte("exe"), 0o700)
	run := ""
	auto := func(p string) error { run = p; return nil }
	flag := filepath.Join(steam, debugFile)
	for range 2 { // повторная установка не должна ничего ломать
		if err := install(s, steam, self, target, auto); err != nil {
			t.Fatal(err)
		}
	}
	// Запуск уже установленной копии не должен затирать саму себя.
	if err := install(s, steam, target, target, auto); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(target)
	if _, err := os.Stat(flag); err != nil || string(b) != "exe" || run != target || !s.Get().OwnsDebugFile {
		t.Fatal("установка")
	}
	if err := uninstall(s, steam, auto); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(flag); err == nil || run != "" || s.Get().Installed {
		t.Fatal("удаление")
	}
	// Чужой файл отладки остаётся на месте.
	os.WriteFile(flag, nil, 0o600)
	if err := install(s, steam, self, target, auto); err != nil {
		t.Fatal(err)
	}
	if err := uninstall(s, steam, auto); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(flag); err != nil {
		t.Fatal("удалён чужой файл")
	}
}
