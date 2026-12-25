package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed page.js
var pageJS string

//go:embed client.js
var clientJS string

type pageKind int

const (
	pageNone      pageKind = iota // не трогаем
	pageCommunity                 // оформление и плагины
	pagePlugins                   // только плагины
	pageStore                     // плагины и фон
	pageClient                    // окна самого клиента: фон и кнопка настроек
)

// Страницы входа, оплаты, торговой площадки и обменов не изменяются никогда.
var blockedSegments = []string{"login", "join", "market", "tradeoffer", "tradeoffers", "trade", "inventory",
	"checkout", "cart", "account", "openid", "mobileconf", "steamguard", "phone", "twofactor", "wallet", "gifts"}

func classify(raw string) pageKind {
	u, err := url.Parse(raw)
	// Окна клиента Steam открываются как about:blank со служебными параметрами.
	if err == nil && u.Scheme == "about" && u.Opaque == "blank" && (u.Query().Has("createflags") || u.Query().Has("browserviewpopup")) {
		return pageClient
	}
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return pageNone
	}
	host := strings.ToLower(u.Hostname())
	if host == "steamloopback.host" {
		return pagePlugins
	}
	if host != "steamcommunity.com" && host != "store.steampowered.com" {
		return pageNone
	}
	for _, seg := range strings.Split(strings.ToLower(u.Path), "/") {
		if slices.Contains(blockedSegments, seg) {
			return pageNone
		}
	}
	if host == "steamcommunity.com" {
		return pageCommunity
	}
	return pageStore
}

// announce — плашка с объявлением администратора.
type announce struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

// pageCmd — команда от плагина на странице Steam (жалоба, значок, бан).
type pageCmd struct {
	Action string `json:"action"`
	ID     string `json:"id"`
	Badge  string `json:"badge"`
	Reason string `json:"reason"`
	Note   string `json:"note"`
	Nonce  string `json:"nonce"`
}

// pageCmdResult — ответ плагину.
type pageCmdResult struct {
	Nonce   string `json:"nonce"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type pageInfo struct {
	Cmd       *pageCmd `json:"cmd"`
	ProfileID string   `json:"profileId"`
	SelfID    string   `json:"selfId"`
	Mini      []string `json:"mini"`
	Sig       string   `json:"sig"`
}

type skin struct {
	NameColor  string       `json:"nameColor,omitempty"`
	Background string       `json:"background,omitempty"`
	Frame      string       `json:"frame,omitempty"`
	Banner     string       `json:"banner,omitempty"`
	Badge      string       `json:"badge,omitempty"`
	Status     string       `json:"status,omitempty"`
	Gradient   string       `json:"gradient,omitempty"`
	Weather    string       `json:"weather,omitempty"`
	Plugins    []PluginInfo `json:"plugins,omitempty"`
}

type payload struct {
	Profile  *skin             `json:"profile"`
	Names    map[string]string `json:"names"`
	Badges   map[string]string `json:"badges,omitempty"`
	Statuses map[string]string `json:"statuses,omitempty"`
	Grads    map[string]string `json:"grads,omitempty"`
	Announce *announce         `json:"announce,omitempty"`
	AdminUI  bool              `json:"adminUi,omitempty"`
	Mods     []string          `json:"mods,omitempty"`
	Sig      string            `json:"sig"`
}

const steamIDBase uint64 = 76561197960265728

type Engine struct {
	store    *Store
	cloud    *Cloud
	sessions map[string]*Session
	reported map[string]bool

	openPanel func() // открывает настройки мода внутри Steam
	cmdHook   func(ctx context.Context, c pageCmd) pageCmdResult
	onQuest   func(task string) // сообщает о действии, за которое может быть задание дня
	questAt   map[string]time.Time

	mu       sync.Mutex
	linked   bool // связь со Steam была хотя бы раз
	online   bool // связь есть сейчас
	status   string
	netError string
}

func NewEngine(s *Store, c *Cloud) *Engine {
	return &Engine{store: s, cloud: c, sessions: map[string]*Session{}, reported: map[string]bool{}, status: "Поиск Steam…"}
}

func (e *Engine) Status() (string, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status, e.netError
}

// Linked сообщает, была ли связь со Steam.
func (e *Engine) Linked() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.linked }

func (e *Engine) Connected() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.online }

func (e *Engine) setStatus(s string) { e.mu.Lock(); e.status = s; e.mu.Unlock() }

func (e *Engine) setNetError(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err == nil {
		e.netError = ""
	} else {
		e.netError = err.Error()
	}
}

func (e *Engine) Run(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		e.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Banned сообщает, заблокирован ли аккаунт, которым вы пользуетесь (по входу в мод и по аккаунту в клиенте Steam).
func (e *Engine) Banned(ctx context.Context) (bool, string) {
	cfg := e.store.Get()
	for _, id := range []string{cfg.SteamID, cfg.SeenID} {
		if b, reason := e.cloud.BanStatus(ctx, id); b {
			return true, reason
		}
	}
	return false, ""
}

func (e *Engine) Tick(ctx context.Context) {
	cfg := e.store.Get()
	if b, _ := e.Banned(ctx); b {
		// Заблокированному аккаунту ничего не изменяем: страницы Steam остаются обычными.
		for id, s := range e.sessions {
			s.ws.Close()
			delete(e.sessions, id)
		}
		e.setStatus("Доступ к SteamSkin для этого аккаунта закрыт.")
		return
	}
	targets, err := listTargets(cfg.DebugPort)
	if err != nil {
		for id, s := range e.sessions {
			s.ws.Close()
			delete(e.sessions, id)
		}
		e.mu.Lock()
		e.online = false
		e.mu.Unlock()
		e.setStatus("Нет связи со Steam. Нажмите «Запустить Steam с модом».")
		return
	}
	e.mu.Lock()
	e.linked, e.online = true, true
	e.mu.Unlock()
	plugins := LoadPlugins(e.store.Dir + "/plugins")
	alive := map[string]bool{}
	n := 0
	for _, t := range targets {
		kind := classify(t.URL)
		if t.Type != "page" || kind == pageNone || t.WS == "" {
			continue
		}
		alive[t.ID] = true
		s := e.sessions[t.ID]
		if s == nil {
			if s, err = attach(cfg.DebugPort, t); err != nil {
				log.Printf("подключение к странице: %v", err)
				continue
			}
			e.sessions[t.ID] = s
		}
		var err error
		if kind != pageClient {
			err = e.plugins(s, t.URL, cfg, plugins)
		}
		if err == nil && kind == pageCommunity {
			err = e.skin(ctx, s, t.URL, cfg, plugins)
		}
		if err == nil {
			err = s.Eval(fontJS+"("+js(t.URL)+","+js(kind == pageClient)+","+js(fontCSS(cfg.Font))+")", nil)
		}
		if err == nil && kind == pageStore {
			e.quest("store")
		}
		if err == nil && kind == pageCommunity {
			e.quest("community")
		}
		if err == nil && (kind == pageCommunity || kind == pageStore || kind == pageClient) {
			err = e.backdrop(s, t.URL, kind == pageClient, cfg)
		}
		if err != nil {
			log.Printf("страница %s: %v", t.URL, err)
			var se *ScriptError
			if !errors.As(err, &se) {
				s.ws.Close()
				delete(e.sessions, t.ID)
			}
			continue
		}
		n++
	}
	for id, s := range e.sessions {
		if !alive[id] {
			s.ws.Close()
			delete(e.sessions, id)
		}
	}
	e.setStatus(fmt.Sprintf("Steam подключён. Изменяемых страниц сейчас: %d", n))
}

// quest не чаще раза в 10 минут передаёт приложению, что пользователь открыл страницу из задания.
func (e *Engine) quest(task string) {
	if e.onQuest == nil {
		return
	}
	if e.questAt == nil {
		e.questAt = map[string]time.Time{}
	}
	if time.Since(e.questAt[task]) < 10*time.Minute {
		return
	}
	e.questAt[task] = time.Now()
	e.onQuest(task)
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (e *Engine) plugins(s *Session, url string, cfg Config, all []Plugin) error {
	active := []string{}
	var run []Plugin
	for _, p := range all {
		if p.Error == "" && slices.Contains(cfg.Enabled, p.ID) && p.Matching(url) {
			active = append(active, p.ID)
			run = append(run, p)
		}
	}
	guard := "if(location.href!==" + js(url) + ")return;"
	// Убираем стили выключенных плагинов. Уже выполненный JS отменить нельзя — нужна перезагрузка страницы.
	err := s.Eval("(()=>{"+guard+"const on="+js(active)+`;for(const el of document.querySelectorAll("style[data-steamskin-plugin]")){const id=el.dataset.steamskinPlugin;if(!on.includes(id)){el.remove();if(window.__steamskinPlugins)delete window.__steamskinPlugins[id].css}}})()`, nil)
	if err != nil {
		return err
	}
	for _, p := range run {
		id := js(p.ID)
		expr := "(()=>{" + guard + "const all=window.__steamskinPlugins||(window.__steamskinPlugins={});const st=all[" + id + "]||(all[" + id + "]={});" +
			"const css=" + js(p.css) + ";if(css&&!st.css){const el=document.createElement('style');el.dataset.steamskinPlugin=" + id + ";el.textContent=css;(document.head||document.documentElement).appendChild(el);st.css=true}" +
			"if(st.js)return;st.js=true;\n;(function(steamskin){\n" + p.js + "\n})(" + js(map[string]any{"settings": effectiveSettings(p, cfg)}) + ");\n})()"
		if err := s.Eval(expr, nil); err != nil {
			var se *ScriptError
			if !errors.As(err, &se) {
				return err
			}
			// Ошибка одного плагина не должна ломать остальные.
			if key := p.ID + se.msg; !e.reported[key] {
				e.reported[key] = true
				log.Printf("плагин %s: %v", p.ID, err)
			}
		}
	}
	return nil
}

func (e *Engine) localSkin(cfg Config, plugins []Plugin) *skin {
	k := &skin{NameColor: cfg.NameColor, Status: cfg.Status, Gradient: cfg.Shop.Gradient, Weather: cfg.Weather,
		Background: dataURL(e.store.LocalImage("background")),
		Frame:      dataURL(e.store.LocalImage("frame")),
		Banner:     dataURL(e.store.LocalImage("banner"))}
	if img := shopImage(cfg.Shop.Background); img != "" {
		k.Background = img
	}
	if img := shopImage(cfg.Shop.Frame); img != "" {
		k.Frame = img
	}
	if cfg.PublishPlugins {
		k.Plugins = enabledInfo(cfg, plugins)
	}
	return k
}

func enabledInfo(cfg Config, plugins []Plugin) []PluginInfo {
	out := []PluginInfo{}
	for _, p := range plugins {
		if p.Error == "" && slices.Contains(cfg.Enabled, p.ID) && len(out) < 20 {
			out = append(out, PluginInfo{p.Name, p.Version})
		}
	}
	return out
}

func (e *Engine) skin(ctx context.Context, s *Session, url string, cfg Config, plugins []Plugin) error {
	var info *pageInfo
	if err := s.Eval(pageJS+"("+js("collect")+","+js(url)+",null)", &info); err != nil || info == nil {
		return err
	}
	if info.Cmd != nil && e.cmdHook != nil {
		res := e.cmdHook(ctx, *info.Cmd)
		_ = s.Eval(`window.dispatchEvent(new CustomEvent("steamskin-result",{detail:`+js(res)+`}))`, nil)
	}
	me := info.SelfID
	if steamIDRe.MatchString(me) && me != cfg.SeenID {
		// Запоминаем аккаунт клиента Steam, чтобы блокировка действовала и без входа в мод.
		_ = e.store.Update(func(c *Config) { c.SeenID = me })
	}
	if me == "" {
		me = cfg.SteamID
	}
	ids := []string{}
	add := func(id string) {
		if steamIDRe.MatchString(id) && id != me && !slices.Contains(cfg.Hidden, id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	add(info.ProfileID)
	miniID := map[string]string{}
	for _, m := range info.Mini {
		n, err := strconv.ParseUint(m, 10, 32)
		if err != nil {
			continue
		}
		id := strconv.FormatUint(steamIDBase+n, 10)
		miniID[m] = id
		add(id)
	}
	remote := map[string]*RemoteProfile{}
	fetch := []string{}
	if cfg.ShowOthers {
		fetch = slices.Clone(ids)
	}
	if steamIDRe.MatchString(me) {
		fetch = append(fetch, me) // свой значок поддержки
	}
	if cfg.APIURL != "" && len(fetch) > 0 {
		r, err := e.cloud.Profiles(ctx, fetch)
		if err != nil {
			e.setNetError(err)
		} else {
			e.setNetError(nil)
		}
		remote = r
	}

	p := payload{Names: map[string]string{}}
	// Метки мода и кнопки на чужих профилях — функции администратора. Остальным они не отправляются вообще.
	if !cfg.NoAnnounce && cfg.APIURL != "" {
		if id, text := e.cloud.Announcement(ctx); text != "" {
			p.Announce = &announce{id, text}
		}
	}
	isAdmin := cfg.Token != "" && cfg.APIURL != "" && e.cloud.IsAdmin(ctx)
	p.AdminUI = isAdmin && !cfg.NoAdminButtons
	for m, id := range miniID {
		if isAdmin && !cfg.NoAdminMarks && remote[id] != nil && id != me {
			p.Mods = append(p.Mods, m)
		}
		if id == me && colorRe.MatchString(cfg.NameColor) {
			p.Names[m] = cfg.NameColor
		} else if r := remote[id]; r != nil && colorRe.MatchString(r.NameColor) {
			p.Names[m] = r.NameColor
		}
		st := ""
		if id == me {
			st = cfg.Status
		} else if r := remote[id]; r != nil && validStatus(r.Status) {
			st = r.Status
		}
		if st != "" {
			if p.Statuses == nil {
				p.Statuses = map[string]string{}
			}
			p.Statuses[m] = st
		}
		if id == me && cfg.Shop.Gradient != "" {
			if p.Grads == nil {
				p.Grads = map[string]string{}
			}
			p.Grads[m] = cfg.Shop.Gradient
		} else if r := remote[id]; r != nil && r.Shop.Gradient != "" && validShop("gradient", r.Shop.Gradient) {
			if p.Grads == nil {
				p.Grads = map[string]string{}
			}
			p.Grads[m] = r.Shop.Gradient
		}
		if k := badgeKind(remote[id]); k != "" {
			if p.Badges == nil {
				p.Badges = map[string]string{}
			}
			p.Badges[m] = k
		}
	}
	if info.ProfileID != "" && info.ProfileID == me {
		p.Profile = e.localSkin(cfg, plugins)
		p.Profile.Badge = badgeKind(remote[me])
		e.quest("profile")
	} else if r := remote[info.ProfileID]; r != nil {
		k := &skin{NameColor: r.NameColor, Plugins: r.Plugins, Badge: badgeKind(r)}
		if validStatus(r.Status) {
			k.Status = r.Status
		}
		if r.Shop.valid() {
			k.Gradient = r.Shop.Gradient
		}
		if validWeather(r.Weather) {
			k.Weather = r.Weather
		}
		for _, img := range []struct {
			kind string
			v    int64
			dst  *string
		}{{"background", r.Background, &k.Background}, {"frame", r.Frame, &k.Frame}, {"banner", r.Banner, &k.Banner}} {
			if img.v <= 0 {
				continue
			}
			b, err := e.cloud.Image(ctx, info.ProfileID, img.kind, img.v)
			if err != nil {
				e.setNetError(err)
				continue
			}
			*img.dst = dataURL(b)
		}
		// Купленные в магазине фон и рамка берутся из самого приложения. Если у зрителя старая версия, остаётся загруженная картинка.
		if r.Shop.valid() {
			if img := shopImage(r.Shop.Background); img != "" {
				k.Background = img
			}
			if img := shopImage(r.Shop.Frame); img != "" {
				k.Frame = img
			}
		}
		p.Profile = k
	}
	sum := sha256.Sum256([]byte(js(p)))
	p.Sig = hex.EncodeToString(sum[:])
	if p.Sig == info.Sig {
		return nil
	}
	return s.Eval(pageJS+"("+js("apply")+","+js(url)+","+js(p)+")", nil)
}

type clientState struct {
	Skip    bool   `json:"skip"`
	Sig     string `json:"sig"`
	Clicked bool   `json:"clicked"`
}

// backdrop накладывает личный фон Steam и ставит кнопку настроек в окна клиента.
func (e *Engine) backdrop(s *Session, url string, client bool, cfg Config) error {
	sig := "off"
	if st, err := os.Stat(e.store.imagePath("client")); err == nil {
		sig = fmt.Sprintf("%d-%d-%d", st.ModTime().UnixNano(), st.Size(), cfg.ClientOpacity)
	}
	call := func(image any, out any) error {
		return s.Eval(clientJS+"("+js(url)+","+js(client)+","+js(sig)+","+js(image)+","+js(cfg.ClientOpacity)+")", out)
	}
	var st *clientState
	if err := call(nil, &st); err != nil || st == nil || st.Skip {
		return err
	}
	if st.Clicked && e.openPanel != nil {
		e.openPanel()
	}
	if st.Sig == sig {
		return nil
	}
	return call(dataURL(e.store.LocalImage("client")), nil)
}
