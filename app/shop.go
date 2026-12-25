package main

import (
	"embed"
	"encoding/base64"
)

// Картинки фонов и рамок лежат внутри приложения: на сервере хранится только список купленного.
//
//go:embed shop/*
var shopFS embed.FS

// ShopSel — что надето из магазина.
type ShopSel struct {
	Background string `json:"background"`
	Frame      string `json:"frame"`
	Gradient   string `json:"gradient"`
}

type shopItem struct{ id, kind string }

var shopItems = []shopItem{
	{"bg_sunset", "background"}, {"bg_neon", "background"}, {"bg_space", "background"}, {"bg_forest", "background"}, {"bg_sakura", "background"}, {"bg_ice", "background"},
	{"fr_gold", "frame"}, {"fr_neon", "frame"}, {"fr_pixel", "frame"}, {"fr_rainbow", "frame"}, {"fr_ice", "frame"},
	{"gr_aurora", "gradient"}, {"gr_fire", "gradient"}, {"gr_ocean", "gradient"}, {"gr_candy", "gradient"}, {"gr_gold", "gradient"},
}

// validShop проверяет, что предмет известен и подходит к своему месту. Пустое значение допустимо: ничего не надето.
func validShop(kind, id string) bool {
	if id == "" {
		return true
	}
	for _, it := range shopItems {
		if it.id == id && it.kind == kind {
			return true
		}
	}
	return false
}

func (s ShopSel) valid() bool {
	return validShop("background", s.Background) && validShop("frame", s.Frame) && validShop("gradient", s.Gradient)
}

func shopFile(id, suffix string) []byte {
	for _, ext := range []string{".jpg", ".png"} {
		if b, err := shopFS.ReadFile("shop/" + id + suffix + ext); err == nil {
			return b
		}
	}
	return nil
}

func shopData(id, suffix string) string {
	b := shopFile(id, suffix)
	if b == nil {
		return ""
	}
	mime := "image/jpeg"
	if len(b) > 4 && b[1] == 'P' && b[2] == 'N' && b[3] == 'G' {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
}

// shopImage возвращает картинку предмета (фон или рамка) в виде data URL; для градиентов пусто.
func shopImage(id string) string {
	if id == "" || id[:2] == "gr" {
		return ""
	}
	return shopData(id, "")
}

// shopThumb возвращает маленькое превью для витрины.
func shopThumb(id string) string {
	if id == "" || id[:2] == "gr" {
		return ""
	}
	if t := shopData(id, "_t"); t != "" {
		return t
	}
	return shopData(id, "")
}
