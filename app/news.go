package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"sync"
	"time"
)

//go:embed news.json
var builtinNews []byte

type NewsItem struct {
	ID     int64  `json:"id"`
	Date   string `json:"date"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Pinned bool   `json:"pinned,omitempty"`
}

type newsCache struct {
	mu    sync.Mutex
	api   string
	at    time.Time
	items []NewsItem
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// News возвращает новости с сервера проекта, а за ними — встроенную историю версий.
func (a *App) News(ctx context.Context) []NewsItem {
	api := a.store.Get().APIURL
	a.news.mu.Lock()
	defer a.news.mu.Unlock()
	if api != a.news.api || time.Since(a.news.at) > 5*time.Minute {
		a.news.api, a.news.at, a.news.items = api, time.Now(), nil
		if api != "" {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			var r struct {
				News []NewsItem `json:"news"`
			}
			if b, err := a.cloud.do(ctx, "GET", "/v1/news", nil, false, 128<<10); err == nil && json.Unmarshal(b, &r) == nil {
				for _, n := range r.News {
					if n.Title != "" && len(a.news.items) < 20 {
						a.news.items = append(a.news.items, NewsItem{ID: n.ID, Date: cut(n.Date, 20), Title: cut(n.Title, 100), Text: cut(n.Text, 1000), Pinned: n.Pinned})
					}
				}
			}
		}
	}
	var own []NewsItem
	_ = json.Unmarshal(builtinNews, &own)
	return append(append([]NewsItem{}, a.news.items...), own...)
}
