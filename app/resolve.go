package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
)

var (
	anyIDRe  = regexp.MustCompile(`7656119\d{10}`)
	vanityRe = regexp.MustCompile(`^[A-Za-z0-9_-]{2,32}$`)
	xmlIDRe  = regexp.MustCompile(`<steamID64>(7656119\d{10})</steamID64>`)
)

func communityBase() string {
	// Переменная нужна только для тестов.
	if v := os.Getenv("STEAMSKIN_COMMUNITY"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://steamcommunity.com"
}

// resolveProfile принимает ссылку на профиль (длинную /profiles/<ID> или короткую /id/<имя>),
// просто SteamID64 или короткое имя и возвращает SteamID64.
func resolveProfile(ctx context.Context, client *http.Client, input string) (string, error) {
	in := strings.TrimSpace(input)
	if m := anyIDRe.FindString(in); m != "" {
		return m, nil
	}
	name := ""
	if vanityRe.MatchString(in) {
		name = in
	} else {
		if !strings.Contains(in, "://") {
			in = "https://" + in
		}
		u, err := url.Parse(in)
		host := ""
		if err == nil {
			host = strings.ToLower(u.Hostname())
		}
		if err != nil || (host != "steamcommunity.com" && host != "www.steamcommunity.com") {
			return "", errors.New("вставьте ссылку на профиль Steam, например steamcommunity.com/id/имя")
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[0] != "id" || !vanityRe.MatchString(parts[1]) {
			return "", errors.New("не удалось найти профиль в ссылке")
		}
		name = parts[1]
	}
	req, err := http.NewRequestWithContext(ctx, "GET", communityBase()+"/id/"+name+"/?xml=1", nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", errors.New("не удалось связаться со Steam, проверьте интернет")
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if m := xmlIDRe.FindSubmatch(b); res.StatusCode == http.StatusOK && m != nil {
		return string(m[1]), nil
	}
	return "", errors.New("профиль не найден: проверьте ссылку")
}
