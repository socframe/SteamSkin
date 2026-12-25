package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var uiHTML []byte

type App struct {
	store  *Store
	cloud  *Cloud
	engine *Engine
	port   int
	key    string
	quit   context.CancelFunc

	mu      sync.Mutex
	state   string // ожидаемый параметр state при входе через Steam
	ticket  string // одноразовый пропуск на страницу настроек
	issued  time.Time
	news    newsCache
	catalog catalogCache
	friends friendsCache
	quests  questCache
	lock    lockState
	cmdMu   sync.Mutex
	cmdAt   time.Time
	goals   goalStore
}

func randomHex() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'self'; frame-ancestors 'none'")
		w.Write(themedHTML(uiHTML, a.store.Get().Theme))
	})
	mux.HandleFunc("GET /auth/callback", a.authCallback)
	mux.HandleFunc("GET /open", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		ok := a.ticket != "" && same(r.URL.Query().Get("t"), a.ticket) && time.Since(a.issued) < time.Minute
		if ok {
			a.ticket = ""
		}
		a.mu.Unlock()
		if !ok {
			http.Error(w, "Ссылка устарела. Нажмите кнопку SteamSkin ещё раз.", http.StatusForbidden)
			return
		}
		http.Redirect(w, r, "/?steam=1#"+a.key, http.StatusFound)
	})

	api := func(pattern string, f func(w http.ResponseWriter, r *http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !same(r.Header.Get("X-Key"), a.key) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if a.isLocked() && pattern != "GET /api/state" && pattern != "POST /api/unlock" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusLocked)
				json.NewEncoder(w).Encode(map[string]any{"error": "Лаунчер заблокирован паролем", "locked": true})
				return
			}
			v, err := f(w, r)
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				v = map[string]string{"error": err.Error()}
			} else if v == nil {
				v = map[string]bool{"ok": true}
			}
			json.NewEncoder(w).Encode(v)
		})
	}

	api("GET /api/state", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if a.isLocked() {
			return map[string]any{"version": version, "locked": true, "lockEnabled": true}, nil
		}
		cfg := a.store.Get()
		status, netErr := a.engine.Status()
		loggedIn := cfg.Token != ""
		cfg.Token = ""
		banned, banReason := a.engine.Banned(r.Context())
		return map[string]any{"version": version, "config": cfg, "loggedIn": loggedIn, "connected": a.engine.Connected(), "status": status, "netError": netErr,
			"banned": banned, "banReason": banReason, "lockEnabled": a.lockEnabled(), "update": a.cloud.Update(r.Context()),
			"plugins": LoadPlugins(filepath.Join(a.store.Dir, "plugins")), "fonts": fontCatalog, "statuses": statusList,
		}, nil
	})
	api("POST /api/settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			APIURL         *string   `json:"apiUrl"`
			DebugPort      *int      `json:"debugPort"`
			NameColor      *string   `json:"nameColor"`
			Font           *string   `json:"font"`
			Theme          *string   `json:"theme"`
			Status         *string   `json:"status"`
			Weather        *string   `json:"weather"`
			ShowOthers     *bool     `json:"showOthers"`
			Streamer       *bool     `json:"streamer"`
			AdminMarks     *bool     `json:"adminMarks"`
			Announce       *bool     `json:"announce"`
			AdminButtons   *bool     `json:"adminButtons"`
			ClientOpacity  *int      `json:"clientOpacity"`
			PublishPlugins *bool     `json:"publishPlugins"`
			Enabled        *[]string `json:"enabledPlugins"`
			Hidden         *[]string `json:"hidden"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			return nil, err
		}
		var api string
		if in.APIURL != nil {
			var err error
			if api, err = normalizeAPI(*in.APIURL); err != nil {
				return nil, err
			}
		}
		if in.NameColor != nil && *in.NameColor != "" && !colorRe.MatchString(*in.NameColor) {
			return nil, errors.New("цвет должен быть в виде #RRGGBB")
		}
		if in.Status != nil && !validStatus(*in.Status) {
			return nil, errors.New("неизвестный статус")
		}
		if in.Weather != nil && !validWeather(*in.Weather) {
			return nil, errors.New("неизвестный эффект")
		}
		if in.Theme != nil && !validTheme(*in.Theme) {
			return nil, errors.New("неизвестная тема")
		}
		if in.Font != nil && !validFont(*in.Font) {
			return nil, errors.New("название шрифта: буквы, цифры, пробел, точка, дефис, до 40 знаков")
		}
		if in.DebugPort != nil && (*in.DebugPort < 1024 || *in.DebugPort > 65535) {
			return nil, errors.New("порт должен быть от 1024 до 65535")
		}
		if in.ClientOpacity != nil && (*in.ClientOpacity < 5 || *in.ClientOpacity > 60) {
			return nil, errors.New("яркость фона должна быть от 5 до 60")
		}
		if in.Hidden != nil {
			for _, id := range *in.Hidden {
				if !steamIDRe.MatchString(id) {
					return nil, errors.New("неверный SteamID64: " + id)
				}
			}
		}
		before := a.store.Get()
		err := a.store.Update(func(c *Config) {
			if in.APIURL != nil && api != c.APIURL {
				// Токен выдан конкретным сервером и другому не отправляется.
				c.APIURL, c.Token, c.SteamID = api, "", ""
			}
			if in.DebugPort != nil {
				c.DebugPort = *in.DebugPort
			}
			if in.NameColor != nil {
				c.NameColor = *in.NameColor
			}
			if in.Font != nil {
				c.Font = *in.Font
			}
			if in.Theme != nil {
				c.Theme = *in.Theme
			}
			if in.Status != nil {
				c.Status = *in.Status
			}
			if in.ClientOpacity != nil {
				c.ClientOpacity = *in.ClientOpacity
			}
			if in.ShowOthers != nil {
				c.ShowOthers = *in.ShowOthers
			}
			if in.Streamer != nil {
				c.Streamer = *in.Streamer
			}
			if in.Weather != nil {
				c.Weather = *in.Weather
			}
			if in.Announce != nil {
				c.NoAnnounce = !*in.Announce
			}
			if in.AdminMarks != nil {
				c.NoAdminMarks = !*in.AdminMarks
			}
			if in.AdminButtons != nil {
				c.NoAdminButtons = !*in.AdminButtons
			}
			if in.PublishPlugins != nil {
				c.PublishPlugins = *in.PublishPlugins
			}
			if in.Enabled != nil {
				c.Enabled = slices.Clone(*in.Enabled)
			}
			if in.Hidden != nil {
				c.Hidden = slices.Clone(*in.Hidden)
			}
		})
		a.cloud.Reset()
		if err == nil {
			after := a.store.Get()
			if after.Status != before.Status && after.Status != "" {
				a.quest("status")
			}
			if after.NameColor != before.NameColor && after.NameColor != "" {
				a.quest("color")
			}
			for _, id := range after.Enabled {
				if !slices.Contains(before.Enabled, id) {
					a.quest("plugin")
					break
				}
			}
		}
		return nil, err
	})
	api("GET /api/image/{kind}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		kind := r.PathValue("kind")
		if _, ok := imageLimits[kind]; !ok {
			return nil, errors.New("неизвестный тип картинки")
		}
		return map[string]string{"url": dataURL(a.store.LocalImage(kind))}, nil
	})
	api("PUT /api/image/{kind}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		kind := r.PathValue("kind")
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			return nil, errors.New("файл слишком большой")
		}
		if err := checkImage(kind, b); err != nil {
			return nil, err
		}
		return nil, os.WriteFile(a.store.imagePath(kind), b, 0o600)
	})
	api("DELETE /api/image/{kind}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		kind := r.PathValue("kind")
		if _, ok := imageLimits[kind]; !ok {
			return nil, errors.New("неизвестный тип картинки")
		}
		if err := os.Remove(a.store.imagePath(kind)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return nil, nil
	})
	api("POST /api/publish", func(w http.ResponseWriter, r *http.Request) (any, error) {
		cfg := a.store.Get()
		plugins := []PluginInfo{}
		if cfg.PublishPlugins {
			plugins = enabledInfo(cfg, LoadPlugins(filepath.Join(a.store.Dir, "plugins")))
		}
		err := a.cloud.Publish(r.Context(), plugins)
		if err == nil {
			a.quest("publish")
		}
		return nil, err
	})
	api("POST /api/unpublish", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, a.cloud.Unpublish(r.Context())
	})
	api("POST /api/login", func(w http.ResponseWriter, r *http.Request) (any, error) {
		cfg := a.store.Get()
		if cfg.APIURL == "" {
			return nil, errors.New("сначала укажите адрес сервера")
		}
		a.mu.Lock()
		a.state = randomHex()
		u := fmt.Sprintf("%s/auth/login?port=%d&state=%s", cfg.APIURL, a.port, a.state)
		a.mu.Unlock()
		return nil, openBrowser(u)
	})
	api("POST /api/logout", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, a.store.Update(func(c *Config) { c.Token, c.SteamID = "", "" })
	})
	api("POST /api/steam", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if b, _ := a.engine.Banned(r.Context()); b {
			return nil, errors.New("доступ к SteamSkin для этого аккаунта закрыт")
		}
		if a.engine.Connected() {
			return nil, showSteam()
		}
		// Работающий без мода Steam перезапускаем только после подтверждения.
		if r.URL.Query().Get("force") == "" && steamRunning() {
			return map[string]bool{"confirm": true}, nil
		}
		return nil, restartSteam(a.store.Get().DebugPort)
	})
	api("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) (any, error) {
		installed := map[string]string{}
		for _, p := range LoadPlugins(filepath.Join(a.store.Dir, "plugins")) {
			installed[p.ID] = p.Version
		}
		return map[string]any{"items": a.CatalogList(r.Context()), "installed": installed}, nil
	})
	api("GET /api/admin", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if a.store.Get().Token == "" {
			return map[string]any{"admin": false, "list": []any{}}, nil
		}
		return a.cloud.AdminInfo(r.Context())
	})
	api("POST /api/admin", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Action  string `json:"action"`
			SteamID string `json:"steamId"`
			Link    string `json:"link"`
			Badge   string `json:"badge"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		if in.Action != "grant" && in.Action != "revoke" {
			return nil, errors.New("неизвестное действие")
		}
		if !steamIDRe.MatchString(in.SteamID) {
			id, err := resolveProfile(r.Context(), a.cloud.http, in.Link)
			if err != nil {
				return nil, err
			}
			in.SteamID = id
		}
		if in.Badge != "star" && in.Badge != "clover" && in.Badge != "owner" {
			in.Badge = "star"
		}
		if err := a.cloud.Admin(r.Context(), in.Action, in.SteamID, in.Badge); err != nil {
			return nil, err
		}
		return map[string]string{"steamId": in.SteamID}, nil
	})
	api("GET /api/admin/stats", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.cloud.AdminStats(r.Context())
	})
	api("GET /api/admin/news", func(w http.ResponseWriter, r *http.Request) (any, error) {
		b, err := a.cloud.do(r.Context(), "GET", "/v1/news", nil, false, 128<<10)
		if err != nil {
			return nil, err
		}
		var out struct {
			News []NewsItem `json:"news"`
		}
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, errors.New("неверный ответ сервера")
		}
		if out.News == nil {
			out.News = []NewsItem{}
		}
		return out, nil
	})
	refreshNews := func() { a.news.mu.Lock(); a.news.at = time.Time{}; a.news.mu.Unlock() }
	api("POST /api/admin/news", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
			return nil, err
		}
		if strings.TrimSpace(in.Title) == "" {
			return nil, errors.New("введите заголовок новости")
		}
		defer refreshNews()
		return nil, a.cloud.NewsPublish(r.Context(), in.Title, in.Text)
	})
	api("POST /api/admin/news/pin", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			ID     int64 `json:"id"`
			Pinned bool  `json:"pinned"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.ID <= 0 {
			return nil, errors.New("неверная новость")
		}
		defer refreshNews()
		return nil, a.cloud.NewsPin(r.Context(), in.ID, in.Pinned)
	})
	api("POST /api/admin/news/delete", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			ID int64 `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.ID <= 0 {
			return nil, errors.New("неверная новость")
		}
		defer refreshNews()
		return nil, a.cloud.NewsDelete(r.Context(), in.ID)
	})
	api("POST /api/admin/batch", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Action string   `json:"action"`
			Badge  string   `json:"badge"`
			Links  []string `json:"links"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			return nil, err
		}
		if in.Action != "grant" && in.Action != "revoke" {
			return nil, errors.New("неизвестное действие")
		}
		if in.Badge != "star" && in.Badge != "clover" && in.Badge != "owner" {
			in.Badge = "star"
		}
		type result struct {
			Link  string `json:"link"`
			ID    string `json:"id"`
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		results := []result{}
		seen := map[string]bool{}
		for _, link := range in.Links {
			if link = strings.TrimSpace(link); link == "" {
				continue
			}
			if len(results) >= 50 {
				return nil, errors.New("за один раз можно не больше 50 ссылок")
			}
			res := result{Link: cut(link, 100)}
			id, err := resolveProfile(r.Context(), a.cloud.http, link)
			if err == nil && seen[id] {
				err = errors.New("повтор")
			}
			if err == nil {
				seen[id] = true
				res.ID = id
				err = a.cloud.Admin(r.Context(), in.Action, id, in.Badge)
			}
			if err != nil {
				res.Error = err.Error()
			} else {
				res.OK = true
			}
			results = append(results, res)
		}
		return map[string]any{"results": results}, nil
	})
	api("GET /api/friends", func(w http.ResponseWriter, r *http.Request) (any, error) {
		list, err := a.ModFriends(r.Context(), r.URL.Query().Get("force") != "")
		if err != nil {
			return nil, err
		}
		a.quest("friends")
		if list == nil {
			list = []Friend{}
		}
		return map[string]any{"friends": list}, nil
	})
	api("POST /api/update/open", func(w http.ResponseWriter, r *http.Request) (any, error) {
		u := a.cloud.Update(r.Context())
		if u == nil {
			return nil, errors.New("новой версии нет")
		}
		return nil, openBrowser(u.URL)
	})
	api("POST /api/report", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Link   string `json:"link"`
			Reason string `json:"reason"`
			Note   string `json:"note"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		id, err := resolveProfile(r.Context(), a.cloud.http, in.Link)
		if err != nil {
			return nil, err
		}
		return nil, a.cloud.Report(r.Context(), id, in.Reason, in.Note)
	})
	api("GET /api/admin/reports", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.cloud.AdminList(r.Context(), "reports")
	})
	api("GET /api/admin/log", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.cloud.AdminList(r.Context(), "log")
	})
	api("GET /api/admin/bans", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.cloud.AdminList(r.Context(), "bans")
	})
	api("POST /api/admin/moderate", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Action  string `json:"action"`
			ID      string `json:"id"`
			Link    string `json:"link"`
			Reason  string `json:"reason"`
			Version string `json:"version"`
			URL     string `json:"url"`
			Notes   string `json:"notes"`
			Amount  int    `json:"amount"`
			Device  bool   `json:"device"`
			IP      bool   `json:"ip"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		body := map[string]string{"reason": cut(in.Reason, 100), "version": cut(in.Version, 20), "url": cut(in.URL, 300), "notes": cut(in.Notes, 300)}
		if in.Device {
			body["device"] = "1"
		}
		if in.IP {
			body["ip"] = "1"
		}
		if in.Action != "release" {
			id := in.ID
			if !steamIDRe.MatchString(id) {
				var err error
				if id, err = resolveProfile(r.Context(), a.cloud.http, in.Link); err != nil {
					return nil, err
				}
			}
			body["id"] = id
			if in.Action == "points" {
				return nil, a.cloud.AdminPoints(r.Context(), id, in.Amount)
			}
		}
		return nil, a.cloud.AdminAction(r.Context(), in.Action, body)
	})
	api("POST /api/admin/claim", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, a.cloud.ClaimAdmin(r.Context())
	})
	api("GET /api/presets", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]any{"presets": a.store.PresetList()}, nil
	})
	namePost := func(f func(string) error) func(http.ResponseWriter, *http.Request) (any, error) {
		return func(w http.ResponseWriter, r *http.Request) (any, error) {
			var in struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
				return nil, err
			}
			return nil, f(strings.TrimSpace(in.Name))
		}
	}
	api("POST /api/presets/save", func(w http.ResponseWriter, r *http.Request) (any, error) {
		res, err := namePost(a.store.PresetSave)(w, r)
		if err == nil {
			a.quest("preset")
		}
		return res, err
	})
	api("POST /api/presets/apply", namePost(a.store.PresetApply))
	api("POST /api/presets/delete", namePost(a.store.PresetDelete))
	api("GET /api/export", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.store.currentLook(), nil
	})
	api("POST /api/import", func(w http.ResponseWriter, r *http.Request) (any, error) {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
		if err != nil {
			return nil, errors.New("файл слишком большой")
		}
		l, imgs, err := parseLook(raw)
		if err != nil {
			return nil, err
		}
		return nil, a.store.applyLook(l, imgs, true)
	})
	api("POST /api/card/apply", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Link string `json:"link"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		err := a.takeCard(r.Context(), in.Link)
		if err == nil {
			a.quest("take")
		}
		return nil, err
	})
	api("GET /api/support", func(w http.ResponseWriter, r *http.Request) (any, error) {
		cfg := a.store.Get()
		out := map[string]any{"loggedIn": cfg.Token != "", "steamId": cfg.SteamID, "bot": "", "price": 0, "supporter": false}
		if cfg.APIURL == "" {
			return out, nil
		}
		bot, price, err := a.cloud.SupportInfo(r.Context())
		if err != nil {
			return nil, err
		}
		out["bot"], out["price"] = bot, price
		if steamIDRe.MatchString(cfg.SteamID) {
			a.cloud.Forget(cfg.SteamID)
			p, _ := a.cloud.Profiles(r.Context(), []string{cfg.SteamID})
			out["supporter"] = badgeKind(p[cfg.SteamID]) != ""
			out["badge"] = badgeKind(p[cfg.SteamID])
		}
		return out, nil
	})
	api("POST /api/plugin/settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := r.URL.Query().Get("id")
		var in struct {
			Values map[string]any `json:"values"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
			return nil, err
		}
		for _, p := range LoadPlugins(filepath.Join(a.store.Dir, "plugins")) {
			if p.ID != id {
				continue
			}
			clean, err := sanitizeSettings(p.Settings, in.Values)
			if err != nil {
				return nil, err
			}
			return nil, a.store.Update(func(c *Config) {
				if c.PluginSettings == nil {
					c.PluginSettings = map[string]map[string]any{}
				}
				if len(clean) == 0 {
					delete(c.PluginSettings, id)
				} else {
					c.PluginSettings[id] = clean
				}
			})
		}
		return nil, errors.New("плагин не найден")
	})
	api("POST /api/catalog/install", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, a.InstallFromCatalog(r.Context(), r.URL.Query().Get("id"))
	})
	api("POST /api/catalog/remove", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := r.URL.Query().Get("id")
		if err := removePlugin(filepath.Join(a.store.Dir, "plugins"), id); err != nil {
			return nil, err
		}
		return nil, a.store.Update(func(c *Config) { c.Enabled = slices.DeleteFunc(c.Enabled, func(x string) bool { return x == id }) })
	})
	api("GET /api/news", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]any{"news": a.News(r.Context())}, nil
	})
	api("POST /api/folder", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, openFolder(filepath.Join(a.store.Dir, "plugins"))
	})
	api("POST /api/show", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, openWindow(a.url())
	})
	api("POST /api/install", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, a.install()
	})
	api("POST /api/uninstall", func(w http.ResponseWriter, r *http.Request) (any, error) {
		steam, err := findSteam()
		if err != nil {
			return nil, err
		}
		return nil, uninstall(a.store, filepath.Dir(steam), setAutostart)
	})
	pwBody := func(w http.ResponseWriter, r *http.Request) (struct{ Current, Password string }, error) {
		var in struct{ Current, Password string }
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		return in, err
	}
	api("POST /api/unlock", func(w http.ResponseWriter, r *http.Request) (any, error) {
		in, err := pwBody(w, r)
		if err != nil {
			return nil, err
		}
		if !a.lockEnabled() {
			return nil, nil
		}
		if err := a.checkPassword(in.Password); err != nil {
			return nil, err
		}
		a.lock.mu.Lock()
		a.lock.unlocked = true
		a.lock.mu.Unlock()
		return nil, nil
	})
	api("POST /api/lock/set", func(w http.ResponseWriter, r *http.Request) (any, error) {
		in, err := pwBody(w, r)
		if err != nil {
			return nil, err
		}
		if a.lockEnabled() {
			if err := a.checkPassword(in.Current); err != nil {
				return nil, err
			}
		}
		if err := a.setLock(in.Password); err != nil {
			return nil, err
		}
		a.lock.mu.Lock()
		a.lock.unlocked = true
		a.lock.mu.Unlock()
		return nil, nil
	})
	api("POST /api/lock/remove", func(w http.ResponseWriter, r *http.Request) (any, error) {
		in, err := pwBody(w, r)
		if err != nil {
			return nil, err
		}
		if !a.lockEnabled() {
			return nil, nil
		}
		if err := a.checkPassword(in.Current); err != nil {
			return nil, err
		}
		return nil, a.removeLock()
	})
	api("POST /api/lock/now", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !a.lockEnabled() {
			return nil, errors.New("сначала поставьте пароль")
		}
		a.lock.mu.Lock()
		a.lock.unlocked = false
		a.lock.mu.Unlock()
		return nil, nil
	})
	api("GET /api/poll", func(w http.ResponseWriter, r *http.Request) (any, error) {
		cfg := a.store.Get()
		if cfg.Token == "" || cfg.APIURL == "" {
			return &PollView{Mine: -1}, nil
		}
		return a.cloud.Poll(r.Context())
	})
	api("POST /api/poll/vote", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Poll   int64 `json:"poll"`
			Option int   `json:"option"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			return nil, err
		}
		return a.cloud.Vote(r.Context(), in.Poll, in.Option)
	})
	api("POST /api/admin/announce", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Text  string `json:"text"`
			Hours int    `json:"hours"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		return nil, a.cloud.AdminAnnounce(r.Context(), in.Text, in.Hours)
	})
	api("POST /api/admin/poll", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Q       string   `json:"q"`
			Options []string `json:"options"`
			Close   bool     `json:"close"`
			Clear   bool     `json:"clear"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		body := map[string]any{}
		switch {
		case in.Clear:
			body["clear"] = true
		case in.Close:
			body["close"] = true
		default:
			body["q"], body["options"] = cut(in.Q, 120), in.Options
		}
		return nil, a.cloud.AdminPoll(r.Context(), body)
	})
	api("GET /api/quests", func(w http.ResponseWriter, r *http.Request) (any, error) {
		st, err := a.Quests(r.Context(), r.URL.Query().Get("force") != "")
		if err != nil {
			return nil, err
		}
		return map[string]any{"state": st, "shop": a.store.Get().Shop}, nil
	})
	api("POST /api/quest/news", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.quest("news")
		return nil, nil
	})
	api("GET /api/shop/thumbs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		out := map[string]string{}
		for _, it := range shopItems {
			if t := shopThumb(it.id); t != "" {
				out[it.id] = t
			}
		}
		return out, nil
	})
	api("POST /api/shop/buy", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Item string `json:"item"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			return nil, err
		}
		known := false
		for _, it := range shopItems {
			known = known || it.id == in.Item
		}
		if !known {
			return nil, errors.New("такого предмета нет")
		}
		st, err := a.cloud.ShopBuy(r.Context(), in.Item)
		if err != nil {
			return nil, err
		}
		a.questSet(st)
		return map[string]any{"state": st}, nil
	})
	api("POST /api/chest", func(w http.ResponseWriter, r *http.Request) (any, error) {
		st, drop, err := a.cloud.ChestOpen(r.Context())
		if err != nil {
			return nil, err
		}
		a.questSet(st)
		return map[string]any{"state": st, "chest": drop}, nil
	})
	api("POST /api/shop/equip", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Kind string `json:"kind"`
			Item string `json:"item"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			return nil, err
		}
		if !validShop(in.Kind, in.Item) {
			return nil, errors.New("предмет не подходит")
		}
		if in.Item != "" {
			st, err := a.Quests(r.Context(), false)
			if err != nil {
				return nil, err
			}
			owned := false
			for _, it := range st.Shop {
				owned = owned || (it.ID == in.Item && it.Owned)
			}
			if !owned {
				return nil, errors.New("сначала купите этот предмет")
			}
		}
		err := a.store.Update(func(c *Config) {
			switch in.Kind {
			case "background":
				c.Shop.Background = in.Item
			case "frame":
				c.Shop.Frame = in.Item
			case "gradient":
				c.Shop.Gradient = in.Item
			}
		})
		return nil, err
	})
	api("GET /api/admin/templates", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]any{"templates": a.store.Get().Templates}, nil
	})
	api("POST /api/admin/templates", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Delete bool `json:"delete"`
			Template
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<13)).Decode(&in); err != nil {
			return nil, err
		}
		var rerr error
		err := a.store.Update(func(c *Config) {
			if in.Delete {
				c.Templates = deleteTemplate(c.Templates, in.Kind, in.Name)
				return
			}
			c.Templates, rerr = addTemplate(c.Templates, in.Template)
		})
		if rerr != nil {
			return nil, rerr
		}
		return map[string]any{"templates": a.store.Get().Templates}, err
	})
	api("POST /api/wish", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			ID string `json:"id"`
			On bool   `json:"on"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			return nil, err
		}
		if !validShopAny(in.ID) {
			return nil, errors.New("неизвестный предмет")
		}
		err := a.store.Update(func(c *Config) { c.Wish = toggleWish(c.Wish, in.ID, in.On) })
		return map[string]any{"wish": a.store.Get().Wish}, err
	})
	api("GET /api/admin/announce", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.cloud.AdminAnnounceInfo(r.Context())
	})
	api("POST /api/admin/banmany", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Links  string `json:"links"`
			Reason string `json:"reason"`
			Device bool   `json:"device"`
			IP     bool   `json:"ip"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
			return nil, err
		}
		fields := strings.Fields(in.Links)
		if len(fields) == 0 {
			return nil, errors.New("вставьте ссылки, по одной в строке")
		}
		if len(fields) > banManyMax {
			return nil, fmt.Errorf("за раз можно не больше %d ссылок", banManyMax)
		}
		var done int
		var failed []string
		seen := map[string]bool{}
		for _, f := range fields {
			id := f
			if !steamIDRe.MatchString(id) {
				var err error
				if id, err = resolveProfile(r.Context(), a.cloud.http, f); err != nil {
					failed = append(failed, cut(f, 60)+": "+err.Error())
					continue
				}
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			body := map[string]string{"id": id, "reason": cut(in.Reason, 100)}
			if in.Device {
				body["device"] = "1"
			}
			if in.IP {
				body["ip"] = "1"
			}
			if err := a.cloud.AdminAction(r.Context(), "ban", body); err != nil {
				failed = append(failed, id+": "+err.Error())
				continue
			}
			done++
		}
		return map[string]any{"done": done, "failed": failed}, nil
	})
	api("GET /api/appeal", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.cloud.AppealStatus(r.Context(), a.accountID())
	})
	api("POST /api/appeal", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		return nil, a.cloud.Appeal(r.Context(), in.Text)
	})
	api("GET /api/report-results", func(w http.ResponseWriter, r *http.Request) (any, error) {
		cfg := a.store.Get()
		if cfg.Token == "" || cfg.APIURL == "" {
			return map[string]any{"results": []ReportResult{}}, nil
		}
		res, err := a.cloud.ReportResults(r.Context())
		if err != nil {
			return map[string]any{"results": []ReportResult{}}, nil
		}
		return map[string]any{"results": res}, nil
	})
	api("GET /api/goals", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.goals.mu.Lock()
		defer a.goals.mu.Unlock()
		return map[string]any{"goals": loadGoals(a.store.Dir)}, nil
	})
	api("POST /api/goals", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in goalAction
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			return nil, err
		}
		a.goals.mu.Lock()
		defer a.goals.mu.Unlock()
		g, err := applyGoal(loadGoals(a.store.Dir), in, time.Now())
		if err != nil {
			return nil, err
		}
		if err := saveGoals(a.store.Dir, g); err != nil {
			return nil, err
		}
		if in.Action == "add" || in.Action == "progress" || in.Action == "done" {
			a.quest("goal")
		}
		return map[string]any{"goals": g}, nil
	})
	api("GET /api/anniversary", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := a.accountID()
		if id == "" {
			return nil, errors.New("войдите через Steam в «Настройках»: так мы узнаем ваш аккаунт")
		}
		since, err := memberSince(r.Context(), a.cloud.http, id)
		if err != nil {
			return nil, err
		}
		return anniversary(since, time.Now().UTC()), nil
	})
	api("POST /api/anniversary/claim", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := a.accountID()
		if id == "" {
			return nil, errors.New("войдите через Steam в «Настройках»")
		}
		since, err := memberSince(r.Context(), a.cloud.http, id)
		if err != nil {
			return nil, err
		}
		info := anniversary(since, time.Now().UTC())
		if !info.Today {
			return nil, errors.New("годовщина ещё не наступила")
		}
		st, err := a.cloud.QuestClaim(r.Context(), "anniv", info.Year)
		if err != nil {
			return nil, err
		}
		a.questSet(st)
		return map[string]any{"state": st}, nil
	})
	api("POST /api/quit", func(w http.ResponseWriter, r *http.Request) (any, error) {
		time.AfterFunc(300*time.Millisecond, a.quit)
		return nil, nil
	})

	// Защита от DNS rebinding: принимаем только обращения по адресу 127.0.0.1.
	host := "127.0.0.1:" + strconv.Itoa(a.port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

// openPanel показывает настройки внутри Steam по одноразовой ссылке.
func (a *App) openPanel() {
	a.mu.Lock()
	a.ticket, a.issued = randomHex(), time.Now()
	u := fmt.Sprintf("http://127.0.0.1:%d/open?t=%s", a.port, a.ticket)
	a.mu.Unlock()
	if err := openInSteam(u); err != nil {
		log.Printf("открытие настроек: %v", err)
	}
}

// Ключ передаётся после «#», поэтому не попадает в запросы и логи.
func (a *App) url() string { return fmt.Sprintf("http://127.0.0.1:%d/#%s", a.port, a.key) }

func (a *App) authCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	token, state := q.Get("token"), q.Get("state")
	a.mu.Lock()
	ok := a.state != "" && same(state, a.state)
	if ok {
		a.state = ""
	}
	a.mu.Unlock()
	// Формат токена: v1.<steamid>.<срок>.<подпись>
	parts := strings.Split(token, ".")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if !ok || len(token) > 300 || len(parts) != 4 || !steamIDRe.MatchString(parts[1]) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, "Вход не выполнен. Начните вход заново из приложения SteamSkin.")
		return
	}
	if err := a.store.Update(func(c *Config) { c.Token, c.SteamID = token, parts[1] }); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "Не удалось сохранить вход.")
		return
	}
	io.WriteString(w, "Готово! Вы вошли. Эту вкладку можно закрыть и вернуться в SteamSkin.")
}

// accountID возвращает SteamID, под которым пользователь вошёл в мод.
func (a *App) accountID() string {
	if id := a.store.Get().SteamID; steamIDRe.MatchString(id) {
		return id
	}
	return ""
}

// pageCommand выполняет команду плагина со страницы Steam. Значки и блокировки доступны только администратору,
// проверка делается здесь и на сервере, а не на странице.
func (a *App) pageCommand(ctx context.Context, c pageCmd) pageCmdResult {
	res := pageCmdResult{Nonce: c.Nonce}
	fail := func(m string) pageCmdResult { res.Message = m; return res }
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if c.Action == "annvote" {
		id, _ := strconv.ParseInt(c.Note, 10, 64)
		v := map[string]int{"up": 1, "down": -1}[c.Reason]
		if id <= 0 || v == 0 {
			return fail("неверный голос")
		}
		if a.store.Get().Token == "" {
			return fail("войдите через Steam в лаунчере")
		}
		if err := a.cloud.AnnounceVote(ctx, id, v); err != nil {
			return fail(err.Error())
		}
		res.OK, res.Message = true, "Спасибо за отзыв"
		return res
	}
	if !steamIDRe.MatchString(c.ID) {
		return fail("неверный SteamID")
	}
	cfg := a.store.Get()
	if cfg.Token == "" || cfg.APIURL == "" {
		return fail("войдите через Steam в лаунчере")
	}
	a.cmdMu.Lock()
	if time.Since(a.cmdAt) < 1500*time.Millisecond {
		a.cmdMu.Unlock()
		return fail("слишком часто, подождите секунду")
	}
	a.cmdAt = time.Now()
	a.cmdMu.Unlock()
	var err error
	msg := "Готово"
	switch c.Action {
	case "report":
		err = a.cloud.Report(ctx, c.ID, c.Reason, c.Note)
		msg = "Жалоба отправлена"
	case "grant", "revoke", "ban", "unban":
		if !a.cloud.IsAdmin(ctx) {
			return fail("это действие только для администратора")
		}
		switch c.Action {
		case "grant", "revoke":
			badge := c.Badge
			if badge != "star" && badge != "clover" && badge != "owner" {
				badge = "star"
			}
			err = a.cloud.Admin(ctx, c.Action, c.ID, badge)
			msg = map[string]string{"grant": "Значок выдан", "revoke": "Значок снят"}[c.Action]
		case "ban":
			err = a.cloud.AdminAction(ctx, "ban", map[string]string{"id": c.ID, "reason": cut(c.Reason, 100), "device": "1"})
			msg = "Пользователь заблокирован"
		case "unban":
			err = a.cloud.AdminAction(ctx, "unban", map[string]string{"id": c.ID})
			msg = "Блокировка снята"
		}
	default:
		return fail("неизвестное действие")
	}
	if err != nil {
		return fail(err.Error())
	}
	res.OK, res.Message = true, msg
	return res
}
