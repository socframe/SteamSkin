package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"
)

var memberSinceRe = regexp.MustCompile(`<memberSince>([A-Za-z]+ \d{1,2}, \d{4})</memberSince>`)

// memberSince читает дату создания аккаунта Steam с открытой страницы профиля.
func memberSince(ctx context.Context, client *http.Client, id string) (time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", communityBase()+"/profiles/"+id+"/?xml=1&l=english", nil)
	if err != nil {
		return time.Time{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return time.Time{}, errors.New("не удалось связаться со Steam, проверьте интернет")
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	m := memberSinceRe.FindSubmatch(b)
	if m == nil {
		return time.Time{}, errors.New("Steam не показывает дату создания аккаунта: сделайте профиль открытым")
	}
	t, err := time.Parse("January 2, 2006", string(m[1]))
	if err != nil {
		return time.Time{}, errors.New("не удалось разобрать дату создания аккаунта")
	}
	return t, nil
}

// AnnivInfo — сведения о годовщине аккаунта.
type AnnivInfo struct {
	Since    string `json:"since"`
	Years    int    `json:"years"`
	Today    bool   `json:"today"`
	DaysLeft int    `json:"daysLeft"`
	Year     int    `json:"year"`
}

// anniversary считает, сколько лет аккаунту и сколько дней до годовщины. 29 февраля в невисокосный год отмечаем 28-го.
func anniversary(since, now time.Time) AnnivInfo {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	next := func(y int) time.Time {
		d := time.Date(y, since.Month(), since.Day(), 0, 0, 0, 0, time.UTC)
		if since.Month() == time.February && since.Day() == 29 && d.Month() != time.February {
			d = time.Date(y, time.February, 28, 0, 0, 0, 0, time.UTC)
		}
		return d
	}
	a := next(today.Year())
	info := AnnivInfo{Since: since.Format("2006-01-02"), Year: today.Year()}
	if a.Equal(today) {
		info.Today, info.Years = true, today.Year()-since.Year()
		return info
	}
	if a.Before(today) {
		a = next(today.Year() + 1)
	}
	info.DaysLeft = int(a.Sub(today).Hours() / 24)
	info.Years = a.Year() - since.Year() - 1
	return info
}
