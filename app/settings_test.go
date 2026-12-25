package main

import "testing"

func TestSettings(t *testing.T) {
	lo, hi := 0.0, 10.0
	defs := validSettings([]Setting{
		{Key: "n", Label: "N", Type: "number", Default: 5.0, Min: &lo, Max: &hi},
		{Key: "b", Type: "bool"},
		{Key: "s", Type: "select", Options: []string{"a", "b"}, Default: "zzz"},
		{Key: "bad key", Type: "text"},
		{Key: "x", Type: "weird"},
	})
	if len(defs) != 3 || defs[2].Default != "a" || defs[1].Label != "b" {
		t.Fatalf("%+v", defs)
	}
	got, err := sanitizeSettings(defs, map[string]any{"n": 99.0, "b": true, "evil": 1.0})
	if err != nil || got["n"] != 10.0 || got["b"] != true || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []map[string]any{{"n": "5"}, {"b": "yes"}, {"s": "c"}} {
		if _, err := sanitizeSettings(defs, bad); err == nil {
			t.Errorf("принято %v", bad)
		}
	}
	p := Plugin{ID: "p", Settings: defs}
	cfg := Config{PluginSettings: map[string]map[string]any{"p": {"n": 3.0, "s": "bogus"}}}
	if e := effectiveSettings(p, cfg); e["n"] != 3.0 || e["s"] != "a" || e["b"] != false {
		t.Fatalf("%v", e)
	}
}
