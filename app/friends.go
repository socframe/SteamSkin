package main

import (
	"context"
	"errors"
	"html"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sync"
	"time"
)

// Friend — друг из Steam, у которого есть оформление SteamSkin.
type Friend struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	NameColor string `json:"nameColor"`
	Status    string `json:"status"`
	Badge     string `json:"badge"`
	Look      bool   `json:"look"`
}

var (
	friendIDRe = regexp.MustCompile(`data-steamid="(7656119\d{10})"`)
	nameXMLRe  = regexp.MustCompile(`<steamID><!\[CDATA\[(.{1,64}?)\]\]></steamID>`)
)

type friendsCache struct {
	mu   sync.Mutex
	me   string
	at   time.Time
	list []Friend
}

// friendIDs читает открытый список друзей на странице Steam. Если список закрыт, вернёт ошибку.
func friendIDs(ctx context.Context, client *http.Client, me string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", communityBase()+"/profiles/"+me+"/friends/", nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("не удалось связаться со Steam, проверьте интернет")
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	var ids []string
	for _, m := range friendIDRe.FindAllSubmatch(b, -1) {
		if id := string(m[1]); id != me && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("список друзей пуст или закрыт: откройте его в Steam → Профиль → Изменить профиль → Настройки приватности → Список друзей: «Открытый»")
	}
	return ids, nil
}

func personaName(ctx context.Context, client *http.Client, id string) string {
	req, err := http.NewRequestWithContext(ctx, "GET", communityBase()+"/profiles/"+id+"/?xml=1", nil)
	if err != nil {
		return ""
	}
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if m := nameXMLRe.FindSubmatch(b); m != nil {
		return cut(html.UnescapeString(string(m[1])), 40)
	}
	return ""
}

// ModFriends возвращает друзей, которые пользуются модом и опубликовали оформление.
func (a *App) ModFriends(ctx context.Context, force bool) ([]Friend, error) {
	cfg := a.store.Get()
	me := cfg.SteamID
	if me == "" {
		me = cfg.SeenID
	}
	if !steamIDRe.MatchString(me) {
		return nil, errors.New("не знаю ваш аккаунт Steam: войдите через Steam в «Настройках» или один раз запустите Steam с модом")
	}
	if cfg.APIURL == "" {
		return nil, errors.New("не задан сервер обмена: укажите его в «Настройках»")
	}
	f := &a.friends
	f.mu.Lock()
	if !force && f.me == me && time.Since(f.at) < 5*time.Minute {
		out := slices.Clone(f.list)
		f.mu.Unlock()
		return out, nil
	}
	f.mu.Unlock()
	ids, err := friendIDs(ctx, a.cloud.http, me)
	if err != nil {
		return nil, err
	}
	profs, err := a.cloud.Profiles(ctx, ids)
	if err != nil && len(profs) == 0 {
		return nil, err
	}
	var out []Friend
	for _, id := range ids {
		p := profs[id]
		if p == nil || !(p.NameColor != "" || p.Background > 0 || p.Frame > 0 || p.Banner > 0 || p.Status != "" || len(p.Plugins) > 0) {
			continue
		}
		out = append(out, Friend{ID: id, NameColor: p.NameColor, Status: p.Status, Badge: badgeKind(p), Look: p.Background > 0 || p.Frame > 0 || p.Banner > 0 || p.NameColor != ""})
		if len(out) >= 60 {
			break
		}
	}
	// Имена тянем только для найденных друзей, по пять запросов одновременно.
	var wg sync.WaitGroup
	sem := make(chan struct{}, 5)
	for i := range out {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i].Name = personaName(ctx, a.cloud.http, out[i].ID)
		}()
	}
	wg.Wait()
	f.mu.Lock()
	f.me, f.at, f.list = me, time.Now(), slices.Clone(out)
	f.mu.Unlock()
	return out, nil
}
