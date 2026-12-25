package main

import (
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// DefaultAPI можно зашить при сборке: -ldflags "-X main.DefaultAPI=https://..."
var DefaultAPI = ""

type Config struct {
	APIURL         string                    `json:"apiUrl"`
	Token          string                    `json:"token"`
	SteamID        string                    `json:"steamId"`
	SeenID         string                    `json:"seenId"`
	DebugPort      int                       `json:"debugPort"`
	NameColor      string                    `json:"nameColor"`
	Font           string                    `json:"font"`
	Theme          string                    `json:"theme"`
	Status         string                    `json:"status"`
	Shop           ShopSel                   `json:"shop"`
	Streamer       bool                      `json:"streamer"`
	DeviceID       string                    `json:"deviceId"`
	NoAnnounce     bool                      `json:"noAnnounce"`
	Templates      []Template                `json:"templates,omitempty"`
	Weather        string                    `json:"weather"`
	Wish           []string                  `json:"wish,omitempty"`
	NoAdminMarks   bool                      `json:"noAdminMarks"`
	NoAdminButtons bool                      `json:"noAdminButtons"`
	ShowOthers     bool                      `json:"showOthers"`
	PublishPlugins bool                      `json:"publishPlugins"`
	Enabled        []string                  `json:"enabledPlugins"`
	Hidden         []string                  `json:"hidden"`
	PluginSettings map[string]map[string]any `json:"pluginSettings"`
	ClientOpacity  int                       `json:"clientOpacity"`
	Installed      bool                      `json:"installed"`
	OwnsDebugFile  bool                      `json:"ownsDebugFile"`
}

var (
	colorRe   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	steamIDRe = regexp.MustCompile(`^7656119\d{10}$`)
)

type Store struct {
	Dir string
	mu  sync.Mutex
	cfg Config
}

func OpenStore(dir string) (st *Store, err error) {
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
		return nil, err
	}
	s := &Store{Dir: dir, cfg: Config{APIURL: DefaultAPI, DebugPort: 8080, ShowOthers: true, ClientOpacity: 25}}
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, s.ensureDevice()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.cfg); err != nil {
		return nil, errors.New("config.json повреждён: " + err.Error())
	}
	if s.cfg.DebugPort < 1 || s.cfg.DebugPort > 65535 {
		s.cfg.DebugPort = 8080
	}
	defer func() {
		if err == nil {
			err = s.ensureDevice()
		}
	}()
	if !s.cfg.Shop.valid() {
		s.cfg.Shop = ShopSel{}
	}
	if !validStatus(s.cfg.Status) {
		s.cfg.Status = ""
	}
	if !validTheme(s.cfg.Theme) {
		s.cfg.Theme = ""
	}
	if !validFont(s.cfg.Font) {
		s.cfg.Font = ""
	}
	if s.cfg.ClientOpacity < 5 || s.cfg.ClientOpacity > 60 {
		s.cfg.ClientOpacity = 25
	}
	return s, nil
}

func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg
	c.Enabled = slices.Clone(c.Enabled)
	c.Hidden = slices.Clone(c.Hidden)
	c.PluginSettings = map[string]map[string]any{}
	for id, m := range s.cfg.PluginSettings {
		c.PluginSettings[id] = maps.Clone(m)
	}
	return c
}

func (s *Store) Update(f func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.cfg)
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.Dir, "config.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.Dir, "config.json"))
}

// normalizeAPI принимает только https (http разрешён лишь для localhost).
func normalizeAPI(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("неверный адрес сервера")
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errors.New("адрес сервера должен начинаться с https://")
	}
	return raw, nil
}

var deviceRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ensureDevice создаёт случайный номер этого лаунчера. Он нужен только для блокировки нарушителей по устройству:
// это не данные о компьютере, а число, которое лаунчер придумал сам. Удалите deviceId из config.json, и номер станет новым.
func (s *Store) ensureDevice() error {
	if deviceRe.MatchString(s.cfg.DeviceID) {
		return nil
	}
	return s.Update(func(c *Config) { c.DeviceID = randomHex()[:32] })
}

// Template — сохранённая заготовка объявления или опроса администратора.
type Template struct {
	Kind    string   `json:"kind"` // "announce" | "poll"
	Name    string   `json:"name"`
	Text    string   `json:"text,omitempty"`
	Hours   int      `json:"hours,omitempty"`
	Options []string `json:"options,omitempty"`
}

// addTemplate добавляет или заменяет заготовку с тем же видом и именем (не больше 30 штук).
func addTemplate(list []Template, t Template) ([]Template, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Text = strings.TrimSpace(t.Text)
	if t.Kind != "announce" && t.Kind != "poll" {
		return list, errors.New("неизвестный вид заготовки")
	}
	if n := len([]rune(t.Name)); n == 0 || n > 40 {
		return list, errors.New("назовите заготовку (до 40 символов)")
	}
	if t.Text == "" || len([]rune(t.Text)) > 200 {
		return list, errors.New("текст заготовки пуст или длиннее 200 символов")
	}
	if t.Kind == "poll" {
		if len(t.Options) < 2 || len(t.Options) > 5 {
			return list, errors.New("в опросе от 2 до 5 вариантов")
		}
		for _, o := range t.Options {
			if o == "" || len([]rune(o)) > 60 {
				return list, errors.New("вариант пуст или слишком длинный")
			}
		}
		t.Hours = 0
	} else {
		t.Options = nil
		if t.Hours < 0 || t.Hours > 720 {
			t.Hours = 24
		}
	}
	out := make([]Template, 0, len(list)+1)
	for _, x := range list {
		if x.Kind != t.Kind || x.Name != t.Name {
			out = append(out, x)
		}
	}
	if len(out) >= 30 {
		return list, errors.New("заготовок уже 30, удалите лишние")
	}
	return append(out, t), nil
}

func deleteTemplate(list []Template, kind, name string) []Template {
	out := make([]Template, 0, len(list))
	for _, x := range list {
		if x.Kind != kind || x.Name != name {
			out = append(out, x)
		}
	}
	return out
}

func validWeather(w string) bool { return w == "" || w == "rain" || w == "snow" || w == "stars" }

// validShopAny — предмет магазина любого вида.
func validShopAny(id string) bool {
	return id != "" && (validShop("background", id) || validShop("frame", id) || validShop("gradient", id))
}

// toggleWish добавляет предмет в список желаний или убирает (не больше 16).
func toggleWish(list []string, id string, on bool) []string {
	out := make([]string, 0, len(list)+1)
	for _, x := range list {
		if x != id && validShopAny(x) {
			out = append(out, x)
		}
	}
	if on && validShopAny(id) && len(out) < 16 {
		out = append(out, id)
	}
	return out
}
