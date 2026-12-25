package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.8.0", "0.7.3", true}, {"0.7.3", "0.7.3", false}, {"0.7.2", "0.7.3", false},
		{"1.0.0", "0.99.99", true}, {"0.10.0", "0.9.0", true}, {"x", "0.1.0", false}, {"1.2", "1.1.0", false},
	}
	for _, c := range cases {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v, нужно %v", c.a, c.b, got, c.want)
		}
	}
}

func TestFriendIDs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "76561198000000013") {
			w.Write([]byte("<html>скрыто</html>"))
			return
		}
		w.Write([]byte(`<div data-steamid="76561198000000001"></div><div data-steamid="76561198000000001"></div><div data-steamid="76561198000000002"></div><div data-steamid="1234"></div>`))
	}))
	defer srv.Close()
	t.Setenv("STEAMSKIN_COMMUNITY", srv.URL)
	ids, err := friendIDs(context.Background(), srv.Client(), "76561198000000002")
	if err != nil || len(ids) != 1 || ids[0] != "76561198000000001" {
		t.Fatalf("друзья: %v %v", ids, err)
	}
	if _, err := friendIDs(context.Background(), srv.Client(), "76561198000000013"); err == nil {
		t.Fatal("закрытый список должен давать понятную ошибку")
	}
}
