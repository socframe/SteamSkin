package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveProfile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/id/vasya/" && r.URL.RawQuery == "xml=1" {
			w.Write([]byte("<profile><steamID64>76561198000000042</steamID64></profile>"))
			return
		}
		w.Write([]byte("<response><error>not found</error></response>"))
	}))
	defer srv.Close()
	t.Setenv("STEAMSKIN_COMMUNITY", srv.URL)
	ok := map[string]string{
		"https://steamcommunity.com/profiles/76561198000000007/": "76561198000000007",
		"76561198000000007":                   "76561198000000007",
		"https://steamcommunity.com/id/vasya": "76561198000000042",
		"steamcommunity.com/id/vasya/":        "76561198000000042",
		"vasya":                               "76561198000000042",
	}
	for in, want := range ok {
		if got, err := resolveProfile(context.Background(), srv.Client(), in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "https://evil.com/id/vasya", "https://steamcommunity.com/id/nobody", "https://steamcommunity.com/id/a/../b", "https://steamcommunity.com/groups/x", "a b"} {
		if got, err := resolveProfile(context.Background(), srv.Client(), bad); err == nil {
			t.Errorf("принято %q -> %q", bad, got)
		}
	}
}
