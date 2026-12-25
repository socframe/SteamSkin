package main

import "testing"

func TestTemplates(t *testing.T) {
	var l []Template
	var err error
	if _, err = addTemplate(l, Template{Kind: "x", Name: "a", Text: "t"}); err == nil {
		t.Fatal("неверный вид принят")
	}
	if _, err = addTemplate(l, Template{Kind: "poll", Name: "a", Text: "q", Options: []string{"1"}}); err == nil {
		t.Fatal("один вариант принят")
	}
	l, err = addTemplate(l, Template{Kind: "announce", Name: "Обновление", Text: "Завтра обновление", Hours: 24})
	if err != nil {
		t.Fatal(err)
	}
	l, _ = addTemplate(l, Template{Kind: "announce", Name: "Обновление", Text: "Другой текст", Hours: 6})
	if len(l) != 1 || l[0].Text != "Другой текст" {
		t.Fatalf("замена не сработала: %v", l)
	}
	l, err = addTemplate(l, Template{Kind: "poll", Name: "Обновление", Text: "Что добавить?", Options: []string{"а", "б"}})
	if err != nil || len(l) != 2 {
		t.Fatal("тот же день под другим видом должен сохраниться", err)
	}
	l = deleteTemplate(l, "announce", "Обновление")
	if len(l) != 1 || l[0].Kind != "poll" {
		t.Fatalf("удаление: %v", l)
	}
}

func TestWish(t *testing.T) {
	l := toggleWish(nil, "bg_space", true)
	if len(l) != 1 {
		t.Fatalf("не добавилось: %v", l)
	}
	if l = toggleWish(l, "нет_такого", true); len(l) != 1 {
		t.Fatalf("неизвестный предмет принят: %v", l)
	}
	if l = toggleWish(l, "bg_space", true); len(l) != 1 {
		t.Fatalf("дубль: %v", l)
	}
	if l = toggleWish(l, "bg_space", false); len(l) != 0 {
		t.Fatalf("не убралось: %v", l)
	}
	if !validWeather("rain") || validWeather("fire") || !validWeather("") {
		t.Fatal("validWeather")
	}
}
