package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type PluginInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// RemoteProfile — то, что прислал сервер. Все поля считаются недоверенными.
type RemoteProfile struct {
	NameColor  string       `json:"nameColor"`
	Background int64        `json:"background"`
	Frame      int64        `json:"frame"`
	Banner     int64        `json:"banner"`
	Plugins    []PluginInfo `json:"plugins"`
	Supporter  bool         `json:"supporter"`
	Badge      string       `json:"badge"`
	Status     string       `json:"status"`
	Weather    string       `json:"weather"`
	Shop       ShopSel      `json:"shop"`
}

// badgeKind возвращает вид значка: "star", "clover" или "" если значка нет.
func badgeKind(r *RemoteProfile) string {
	if r == nil || !r.Supporter {
		return ""
	}
	if r.Badge == "clover" || r.Badge == "owner" {
		return r.Badge
	}
	return "star"
}

type cachedProfile struct {
	p  *RemoteProfile
	at time.Time
}

type cachedImage struct {
	b   []byte
	err error
	at  time.Time
}

type Cloud struct {
	store *Store
	http  *http.Client
	mu    sync.Mutex
	prof  map[string]cachedProfile
	img   map[string]cachedImage
	size  int
	mod   moderation

	adminAt  time.Time
	adminFor string
	adminVal bool
}

// IsAdmin сообщает, администратор ли вы. Ответ запоминается на две минуты.
func (c *Cloud) IsAdmin(ctx context.Context) bool {
	cfg := c.store.Get()
	if cfg.Token == "" || cfg.APIURL == "" {
		return false
	}
	c.mu.Lock()
	if c.adminFor == cfg.Token+cfg.APIURL && time.Since(c.adminAt) < 2*time.Minute {
		v := c.adminVal
		c.mu.Unlock()
		return v
	}
	c.mu.Unlock()
	info, err := c.AdminInfo(ctx)
	v := err == nil && info["admin"] == true
	c.mu.Lock()
	c.adminFor, c.adminAt, c.adminVal = cfg.Token+cfg.APIURL, time.Now(), v
	c.mu.Unlock()
	return v
}

const profileTTL = 2 * time.Minute

func NewCloud(s *Store) *Cloud {
	c := &Cloud{store: s, http: &http.Client{
		Timeout: 20 * time.Second,
		// Редиректы запрещены, чтобы токен и запросы не уходили на другой адрес.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	c.Reset()
	return c
}

func (c *Cloud) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prof, c.img, c.size = map[string]cachedProfile{}, map[string]cachedImage{}, 0
	c.adminAt = time.Time{}
}

func (c *Cloud) do(ctx context.Context, method, path string, body []byte, auth bool, limit int) ([]byte, error) {
	token := ""
	if auth {
		if token = c.store.Get().Token; token == "" {
			return nil, errors.New("сначала войдите через Steam")
		}
	}
	return c.send(ctx, method, path, body, token, limit)
}

// Admin выдаёт или снимает значок. Сервер сам проверяет, что вы администратор.
func (c *Cloud) Admin(ctx context.Context, action, id, badge string) error {
	j, _ := json.Marshal(map[string]string{"id": id, "badge": badge})
	_, err := c.do(ctx, "POST", "/v1/me/admin/"+action, j, true, 4096)
	c.Forget(id)
	return err
}

// ClaimAdmin назначает вас администратором, если на сервере его ещё нет.
func (c *Cloud) ClaimAdmin(ctx context.Context) error {
	_, err := c.do(ctx, "POST", "/v1/me/admin/claim", nil, true, 4096)
	return err
}

// AdminStats — статистика сервера для владельца.
func (c *Cloud) AdminStats(ctx context.Context) (map[string]any, error) {
	b, err := c.do(ctx, "GET", "/v1/me/admin/stats", nil, true, 8192)
	if err != nil {
		return nil, err
	}
	var r struct {
		Users      int            `json:"users"`
		NewUsers7d int            `json:"newUsers7d"`
		Published  int            `json:"published"`
		Supporters int            `json:"supporters"`
		Badges     map[string]int `json:"badges"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, errors.New("неверный ответ сервера")
	}
	return map[string]any{"users": r.Users, "newUsers7d": r.NewUsers7d, "published": r.Published, "supporters": r.Supporters,
		"star": r.Badges["star"], "clover": r.Badges["clover"], "owner": r.Badges["owner"]}, nil
}

// NewsPublish добавляет новость в рассылку проекта (видна всем пользователям мода).
func (c *Cloud) NewsPublish(ctx context.Context, title, text string) error {
	j, _ := json.Marshal(map[string]string{"title": title, "text": text})
	_, err := c.do(ctx, "POST", "/v1/me/admin/news", j, true, 4096)
	return err
}

// NewsPin закрепляет новость (она показывается выше остальных) или снимает закрепление.
func (c *Cloud) NewsPin(ctx context.Context, id int64, pinned bool) error {
	j, _ := json.Marshal(map[string]any{"pin": id, "value": pinned})
	_, err := c.do(ctx, "POST", "/v1/me/admin/news", j, true, 4096)
	return err
}

func (c *Cloud) NewsDelete(ctx context.Context, id int64) error {
	j, _ := json.Marshal(map[string]int64{"id": id})
	_, err := c.do(ctx, "DELETE", "/v1/me/admin/news", j, true, 4096)
	return err
}

type AdminEntry struct {
	ID     string `json:"id"`
	Badge  string `json:"badge"`
	Since  int64  `json:"since"`
	Manual bool   `json:"manual"`
}

// AdminInfo сообщает, администратор ли вы, и список обладателей значков.
func (c *Cloud) AdminInfo(ctx context.Context) (map[string]any, error) {
	b, err := c.do(ctx, "GET", "/v1/me/admin", nil, true, 1<<20)
	if err != nil {
		return nil, err
	}
	var r struct {
		Admin     bool         `json:"admin"`
		Claimable bool         `json:"claimable"`
		List      []AdminEntry `json:"list"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, errors.New("неверный ответ сервера")
	}
	out := []AdminEntry{}
	for _, e := range r.List {
		if steamIDRe.MatchString(e.ID) {
			if e.Badge != "clover" && e.Badge != "owner" {
				e.Badge = "star"
			}
			out = append(out, e)
		}
	}
	return map[string]any{"admin": r.Admin, "claimable": r.Claimable, "list": out}, nil
}

func (c *Cloud) send(ctx context.Context, method, path string, body []byte, token string, limit int) ([]byte, error) {
	cfg := c.store.Get()
	if cfg.APIURL == "" {
		return nil, errors.New("не указан адрес сервера")
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.APIURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if deviceRe.MatchString(cfg.DeviceID) {
		req.Header.Set("X-Device", cfg.DeviceID)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("сервер недоступен: %w", err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errors.New("слишком большой ответ сервера")
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &e)
		return nil, fmt.Errorf("сервер ответил %d %s", res.StatusCode, e.Error)
	}
	return b, nil
}

// Profiles возвращает профили пользователей мода; отсутствие тоже кэшируется.
func (c *Cloud) Profiles(ctx context.Context, ids []string) (map[string]*RemoteProfile, error) {
	out := map[string]*RemoteProfile{}
	var need []string
	c.mu.Lock()
	for _, id := range ids {
		if e, ok := c.prof[id]; ok && time.Since(e.at) < profileTTL {
			if e.p != nil {
				out[id] = e.p
			}
		} else {
			need = append(need, id)
		}
	}
	c.mu.Unlock()
	for len(need) > 0 {
		n := min(len(need), 50)
		batch := need[:n]
		need = need[n:]
		b, err := c.do(ctx, "GET", "/v1/profiles?ids="+strings.Join(batch, ","), nil, false, 1<<20)
		var r struct {
			Profiles map[string]*RemoteProfile `json:"profiles"`
		}
		if err == nil {
			err = json.Unmarshal(b, &r)
		}
		c.mu.Lock()
		for _, id := range batch {
			p := r.Profiles[id]
			// При ошибке тоже запоминаем «пусто», чтобы не долбить сервер каждые 2 секунды.
			c.prof[id] = cachedProfile{p, time.Now()}
			if p != nil {
				out[id] = p
			}
		}
		c.mu.Unlock()
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// Forget сбрасывает кэш профиля, чтобы статус поддержки обновился сразу.
func (c *Cloud) Forget(id string) {
	c.mu.Lock()
	delete(c.prof, id)
	c.mu.Unlock()
}

// SupportInfo спрашивает у сервера имя бота и цену значка.
func (c *Cloud) SupportInfo(ctx context.Context) (bot string, price int, err error) {
	b, err := c.do(ctx, "GET", "/v1/support", nil, false, 4096)
	if err != nil {
		return "", 0, err
	}
	var r struct {
		Bot   string `json:"bot"`
		Price int    `json:"price"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return "", 0, errors.New("неверный ответ сервера")
	}
	if !botRe.MatchString(r.Bot) {
		r.Bot = ""
	}
	if r.Price < 1 || r.Price > 100000 {
		r.Price = 0
	}
	return r.Bot, r.Price, nil
}

var botRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,64}$`)

func (c *Cloud) Image(ctx context.Context, id, kind string, v int64) ([]byte, error) {
	key := fmt.Sprintf("%s/%s?v=%d", id, kind, v)
	c.mu.Lock()
	e, ok := c.img[key]
	c.mu.Unlock()
	// Удачные ответы живут 10 минут, ошибки — минуту: так не тратится лимит сервера.
	if ok && (e.err == nil && time.Since(e.at) < 10*time.Minute || e.err != nil && time.Since(e.at) < time.Minute) {
		return e.b, e.err
	}
	b, err := c.do(ctx, "GET", "/v1/image/"+key, nil, false, imageLimits[kind])
	if err == nil {
		err = checkImage(kind, b)
	}
	if err != nil {
		b = nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.size > 64<<20 {
		c.img, c.size = map[string]cachedImage{}, 0
	}
	c.size += len(b) - len(c.img[key].b)
	c.img[key] = cachedImage{b, err, time.Now()}
	return b, err
}

func (c *Cloud) Publish(ctx context.Context, plugins []PluginInfo) error {
	cfg := c.store.Get()
	body := map[string]any{"nameColor": cfg.NameColor, "status": cfg.Status, "weather": cfg.Weather, "background": nil, "frame": nil, "banner": nil, "plugins": plugins, "shop": cfg.Shop}
	for _, kind := range sharedKinds {
		img := c.store.LocalImage(kind)
		if img == nil {
			continue
		}
		b, err := c.do(ctx, "PUT", "/v1/me/image/"+kind, img, true, 4096)
		if err != nil {
			return err
		}
		var r struct {
			V int64 `json:"v"`
		}
		if err := json.Unmarshal(b, &r); err != nil || r.V <= 0 {
			return errors.New("неверный ответ сервера")
		}
		body[kind] = r.V
	}
	j, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, "PUT", "/v1/me", j, true, 4096)
	c.Reset()
	return err
}

func (c *Cloud) Unpublish(ctx context.Context) error {
	_, err := c.do(ctx, "DELETE", "/v1/me", nil, true, 4096)
	c.Reset()
	return err
}
