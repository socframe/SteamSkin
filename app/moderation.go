package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---- блокировка, обновления и жалобы

type banEntry struct {
	banned bool
	reason string
	at     time.Time
}

type moderation struct {
	mu      sync.Mutex
	bans    map[string]banEntry
	release Release
	relAt   time.Time
	relAPI  string

	annAt   time.Time
	annID   int64
	annText string
}

// Release — последняя версия, которую объявил администратор.
type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Notes   string `json:"notes"`
}

const modTTL = 2 * time.Minute

// BanStatus спрашивает сервер, заблокирован ли аккаунт. Если сервер недоступен, считаем, что нет:
// блокировка не должна срабатывать из-за сбоя сети.
func (c *Cloud) BanStatus(ctx context.Context, id string) (bool, string) {
	if !steamIDRe.MatchString(id) || c.store.Get().APIURL == "" {
		return false, ""
	}
	c.mod.mu.Lock()
	if e, ok := c.mod.bans[id]; ok && time.Since(e.at) < modTTL {
		c.mod.mu.Unlock()
		return e.banned, e.reason
	}
	c.mod.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	b, err := c.do(ctx, "GET", "/v1/ban/"+id, nil, false, 4096)
	var r struct {
		Banned bool   `json:"banned"`
		Reason string `json:"reason"`
	}
	if err != nil || json.Unmarshal(b, &r) != nil {
		// Сбой сети не блокирует, но и не повторяется каждую секунду.
		r.Banned, r.Reason = false, ""
	}
	r.Reason = cut(r.Reason, 100)
	c.mod.mu.Lock()
	if c.mod.bans == nil {
		c.mod.bans = map[string]banEntry{}
	}
	c.mod.bans[id] = banEntry{r.Banned, r.Reason, time.Now()}
	c.mod.mu.Unlock()
	return r.Banned, r.Reason
}

func (c *Cloud) forgetMod() {
	c.mod.mu.Lock()
	c.mod.bans, c.mod.relAt = nil, time.Time{}
	c.mod.mu.Unlock()
}

// newer сообщает, что версия a новее b (в виде 1.2.3).
func newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	if len(pa) != 3 || len(pb) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		x, e1 := strconv.Atoi(pa[i])
		y, e2 := strconv.Atoi(pb[i])
		if e1 != nil || e2 != nil {
			return false
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// Update возвращает объявление о новой версии, если она новее запущенной.
func (c *Cloud) Update(ctx context.Context) *Release {
	api := c.store.Get().APIURL
	if api == "" {
		return nil
	}
	c.mod.mu.Lock()
	if c.mod.relAPI == api && time.Since(c.mod.relAt) < 15*time.Minute {
		r := c.mod.release
		c.mod.mu.Unlock()
		return pickRelease(r)
	}
	c.mod.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var r Release
	if b, err := c.do(ctx, "GET", "/v1/release", nil, false, 4096); err == nil {
		_ = json.Unmarshal(b, &r)
	}
	if !strings.HasPrefix(r.URL, "https://") || len(r.URL) > 300 {
		r = Release{}
	}
	r.Version, r.Notes = cut(r.Version, 20), cut(r.Notes, 300)
	c.mod.mu.Lock()
	c.mod.release, c.mod.relAt, c.mod.relAPI = r, time.Now(), api
	c.mod.mu.Unlock()
	return pickRelease(r)
}

func pickRelease(r Release) *Release {
	if r.Version != "" && r.URL != "" && newer(r.Version, version) {
		return &r
	}
	return nil
}

// Report отправляет жалобу на оформление другого пользователя.
func (c *Cloud) Report(ctx context.Context, id, reason, note string) error {
	j, _ := json.Marshal(map[string]string{"id": id, "reason": reason, "note": cut(note, 150)})
	_, err := c.do(ctx, "POST", "/v1/me/report", j, true, 4096)
	return err
}

// AdminList читает список жалоб или блокировок (только администратор).
func (c *Cloud) AdminList(ctx context.Context, what string) (json.RawMessage, error) {
	if what != "reports" && what != "bans" && what != "log" {
		return nil, errors.New("неизвестный список")
	}
	b, err := c.do(ctx, "GET", "/v1/me/admin/"+what, nil, true, 256<<10)
	return json.RawMessage(b), err
}

// AdminAction: ban, unban, dismiss, wipe, release.
func (c *Cloud) AdminAction(ctx context.Context, action string, body map[string]string) error {
	switch action {
	case "ban", "unban", "dismiss", "wipe", "release":
	default:
		return errors.New("неизвестное действие")
	}
	j, _ := json.Marshal(body)
	_, err := c.do(ctx, "POST", "/v1/me/admin/"+action, j, true, 4096)
	c.forgetMod()
	return err
}

// Announcement возвращает объявление администратора (пустой текст, если его нет). Ответ запоминается на две минуты.
func (c *Cloud) Announcement(ctx context.Context) (int64, string) {
	if c.store.Get().APIURL == "" {
		return 0, ""
	}
	c.mod.mu.Lock()
	if !c.mod.annAt.IsZero() && time.Since(c.mod.annAt) < modTTL {
		id, text := c.mod.annID, c.mod.annText
		c.mod.mu.Unlock()
		return id, text
	}
	c.mod.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var r struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
	}
	if b, err := c.do(ctx, "GET", "/v1/announce", nil, false, 4096); err != nil || json.Unmarshal(b, &r) != nil {
		r.ID, r.Text = 0, ""
	}
	r.Text = cut(r.Text, 200)
	c.mod.mu.Lock()
	c.mod.annAt, c.mod.annID, c.mod.annText = time.Now(), r.ID, r.Text
	c.mod.mu.Unlock()
	return r.ID, r.Text
}

// PollView — опрос и, если можно, итоги.
type PollView struct {
	Poll *struct {
		ID      int64    `json:"id"`
		Q       string   `json:"q"`
		Options []string `json:"options"`
		Closed  bool     `json:"closed"`
	} `json:"poll"`
	Mine   int   `json:"mine"`
	Counts []int `json:"counts"`
	Total  int   `json:"total"`
}

func cleanPoll(v *PollView) *PollView {
	if v.Poll != nil {
		v.Poll.Q = cut(v.Poll.Q, 120)
		if len(v.Poll.Options) > 5 {
			v.Poll.Options = v.Poll.Options[:5]
		}
		for i := range v.Poll.Options {
			v.Poll.Options[i] = cut(v.Poll.Options[i], 60)
		}
		if len(v.Counts) != len(v.Poll.Options) {
			v.Counts = nil
		}
	}
	return v
}

func (c *Cloud) pollCall(ctx context.Context, method, path string, body any) (*PollView, error) {
	var j []byte
	if body != nil {
		j, _ = json.Marshal(body)
	}
	b, err := c.do(ctx, method, path, j, true, 64<<10)
	if err != nil {
		return nil, err
	}
	var v PollView
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, errors.New("неверный ответ сервера")
	}
	return cleanPoll(&v), nil
}

func (c *Cloud) Poll(ctx context.Context) (*PollView, error) {
	return c.pollCall(ctx, "GET", "/v1/me/poll", nil)
}

func (c *Cloud) Vote(ctx context.Context, poll int64, option int) (*PollView, error) {
	return c.pollCall(ctx, "POST", "/v1/me/vote", map[string]any{"poll": poll, "option": option})
}

// AdminAnnounce ставит объявление на hours часов (0 — без срока). Пустой текст убирает его.
func (c *Cloud) AdminAnnounce(ctx context.Context, text string, hours int) error {
	j, _ := json.Marshal(map[string]any{"text": cut(text, 200), "hours": hours})
	_, err := c.do(ctx, "POST", "/v1/me/admin/announce", j, true, 4096)
	c.mod.mu.Lock()
	c.mod.annAt = time.Time{}
	c.mod.mu.Unlock()
	return err
}

// AdminPoll создаёт опрос (q и options), закрывает (close) или убирает (clear) его.
func (c *Cloud) AdminPoll(ctx context.Context, body map[string]any) error {
	j, _ := json.Marshal(body)
	_, err := c.do(ctx, "POST", "/v1/me/admin/poll", j, true, 4096)
	return err
}

const banManyMax = 50

// AnnounceVote — отзыв об объявлении: 1 или -1.
func (c *Cloud) AnnounceVote(ctx context.Context, id int64, v int) error {
	j, _ := json.Marshal(map[string]any{"id": id, "v": v})
	_, err := c.do(ctx, "POST", "/v1/me/announce/vote", j, true, 4096)
	return err
}

// AdminAnnounceInfo — текущее объявление с числом отзывов (только администратор).
func (c *Cloud) AdminAnnounceInfo(ctx context.Context) (json.RawMessage, error) {
	b, err := c.do(ctx, "GET", "/v1/me/admin/announce", nil, true, 4096)
	return json.RawMessage(b), err
}

// AppealView — состояние блокировки для окна «Доступ закрыт».
type AppealView struct {
	Banned bool   `json:"banned"`
	Reason string `json:"reason"`
	Until  int64  `json:"until"`
	Appeal string `json:"appeal"` // "", "pending", "denied"
}

// AppealStatus спрашивает сервер о блокировке и состоянии апелляции (без кэша: вызывается по действию человека).
func (c *Cloud) AppealStatus(ctx context.Context, id string) (*AppealView, error) {
	if !steamIDRe.MatchString(id) {
		return nil, errors.New("не удалось определить аккаунт Steam")
	}
	b, err := c.do(ctx, "GET", "/v1/ban/"+id, nil, false, 4096)
	if err != nil {
		return nil, err
	}
	var v AppealView
	if json.Unmarshal(b, &v) != nil {
		return nil, errors.New("непонятный ответ сервера")
	}
	v.Reason = cut(v.Reason, 100)
	if v.Appeal != "pending" && v.Appeal != "denied" {
		v.Appeal = ""
	}
	return &v, nil
}

// Appeal отправляет администратору одно сообщение с просьбой снять блокировку.
func (c *Cloud) Appeal(ctx context.Context, text string) error {
	text = cut(strings.TrimSpace(text), 300)
	if text == "" {
		return errors.New("напишите, почему блокировку стоит снять")
	}
	j, _ := json.Marshal(map[string]string{"text": text})
	_, err := c.do(ctx, "POST", "/v1/me/appeal", j, true, 4096)
	return err
}

// ReportResult — итог рассмотренной вами жалобы.
type ReportResult struct {
	Outcome string `json:"o"`
	At      int64  `json:"t"`
}

// ReportResults забирает итоги жалоб, которые вы отправляли (сервер отдаёт их один раз).
func (c *Cloud) ReportResults(ctx context.Context) ([]ReportResult, error) {
	b, err := c.do(ctx, "GET", "/v1/me/reports/result", nil, true, 8192)
	if err != nil {
		return nil, err
	}
	var r struct {
		Results []ReportResult `json:"results"`
	}
	if json.Unmarshal(b, &r) != nil {
		return nil, errors.New("непонятный ответ сервера")
	}
	if len(r.Results) > 10 {
		r.Results = r.Results[:10]
	}
	return r.Results, nil
}
