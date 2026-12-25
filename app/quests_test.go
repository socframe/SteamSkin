package main

import (
	"testing"
	"time"
)

func TestShopValidation(t *testing.T) {
	for _, c := range []struct {
		kind, id string
		ok       bool
	}{{"background", "bg_sunset", true}, {"frame", "fr_gold", true}, {"gradient", "gr_fire", true}, {"frame", "", true},
		{"frame", "bg_sunset", false}, {"gradient", "fr_gold", false}, {"background", "../x", false}, {"background", "nope", false}} {
		if validShop(c.kind, c.id) != c.ok {
			t.Errorf("validShop(%q,%q) != %v", c.kind, c.id, c.ok)
		}
	}
	for _, it := range shopItems {
		if it.kind == "gradient" {
			continue
		}
		if shopImage(it.id) == "" || shopThumb(it.id) == "" {
			t.Errorf("нет картинки для %s", it.id)
		}
	}
	if (ShopSel{Frame: "bg_sunset"}).valid() {
		t.Error("рамка из фона принята")
	}
}

func TestGoals(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	g, err := applyGoal(nil, goalAction{Action: "add", Text: " Пройти игру ", Target: 3}, now)
	if err != nil || len(g) != 1 || g[0].Text != "Пройти игру" || g[0].Target != 3 {
		t.Fatalf("add: %v %v", g, err)
	}
	id := g[0].ID
	g, _ = applyGoal(g, goalAction{Action: "progress", ID: id, Delta: 10}, now)
	if g[0].Progress != 3 || !g[0].Done || g[0].DoneAt != "2026-12-20" {
		t.Errorf("progress: %+v", g[0])
	}
	g, _ = applyGoal(g, goalAction{Action: "progress", ID: id, Delta: -1}, now)
	if g[0].Progress != 2 || g[0].Done || g[0].DoneAt != "" {
		t.Errorf("rollback: %+v", g[0])
	}
	if _, err := applyGoal(g, goalAction{Action: "add", Text: "x", Target: 10000}, now); err == nil {
		t.Error("слишком много шагов принято")
	}
	if _, err := applyGoal(g, goalAction{Action: "add", Text: "a\x00b"}, now); err == nil {
		t.Error("служебные символы приняты")
	}
	if _, err := applyGoal(g, goalAction{Action: "progress", ID: 1, Delta: 1}, now); err == nil {
		t.Error("несуществующая цель")
	}
	g, _ = applyGoal(g, goalAction{Action: "delete", ID: id}, now)
	if len(g) != 0 {
		t.Error("не удалилась")
	}
	dir := t.TempDir()
	if err := saveGoals(dir, []Goal{{ID: 1, Text: "ok", Target: 2, Progress: 1}, {ID: 2, Text: "bad", Target: 0}}); err != nil {
		t.Fatal(err)
	}
	if got := loadGoals(dir); len(got) != 1 || got[0].ID != 1 {
		t.Errorf("load фильтрует мусор: %v", got)
	}
}

func TestAnniversary(t *testing.T) {
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 12, 0, 0, 0, time.UTC) }
	since := d(2012, time.August, 3)
	if a := anniversary(since, d(2026, time.August, 3)); !a.Today || a.Years != 14 {
		t.Errorf("сегодня: %+v", a)
	}
	if a := anniversary(since, d(2026, time.August, 1)); a.Today || a.DaysLeft != 2 || a.Years != 13 {
		t.Errorf("скоро: %+v", a)
	}
	if a := anniversary(since, d(2026, time.August, 4)); a.DaysLeft != 364 || a.Years != 14 {
		t.Errorf("прошла: %+v", a)
	}
	leap := d(2012, time.February, 29)
	if a := anniversary(leap, d(2027, time.February, 28)); !a.Today || a.Years != 15 {
		t.Errorf("29 февраля в невисокосный: %+v", a)
	}
	if a := anniversary(leap, d(2028, time.February, 29)); !a.Today {
		t.Errorf("29 февраля в високосный: %+v", a)
	}
}
