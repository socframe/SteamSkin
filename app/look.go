package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
)

const lookFormat = "steamskin-look"

// Look — оформление целиком: его можно сохранить в набор, выгрузить в файл и загрузить обратно.
type Look struct {
	Format        string            `json:"format"`
	Version       int               `json:"version"`
	NameColor     string            `json:"nameColor"`
	Font          string            `json:"font"`
	Status        string            `json:"status"`
	ClientOpacity int               `json:"clientOpacity"`
	Images        map[string]string `json:"images,omitempty"` // base64 без префикса
}

var imageKinds = []string{"background", "frame", "banner", "client"}

func (s *Store) currentLook() Look {
	c := s.Get()
	l := Look{Format: lookFormat, Version: 1, NameColor: c.NameColor, Font: c.Font, Status: c.Status, ClientOpacity: c.ClientOpacity, Images: map[string]string{}}
	for _, k := range imageKinds {
		if b := s.LocalImage(k); b != nil {
			l.Images[k] = base64.StdEncoding.EncodeToString(b)
		}
	}
	return l
}

// parseLook разбирает и строго проверяет оформление из файла или набора. Файлу из интернета не доверяем.
func parseLook(raw []byte) (Look, map[string][]byte, error) {
	var l Look
	if err := json.Unmarshal(raw, &l); err != nil {
		return l, nil, errors.New("это не файл оформления SteamSkin")
	}
	if l.Format != lookFormat || l.Version != 1 {
		return l, nil, errors.New("это не файл оформления SteamSkin или он от другой версии")
	}
	if l.NameColor != "" && !colorRe.MatchString(l.NameColor) {
		return l, nil, errors.New("в файле неверный цвет ника")
	}
	if !validFont(l.Font) {
		return l, nil, errors.New("в файле неверное название шрифта")
	}
	if !validStatus(l.Status) {
		return l, nil, errors.New("в файле неизвестный статус")
	}
	if l.ClientOpacity != 0 && (l.ClientOpacity < 5 || l.ClientOpacity > 60) {
		return l, nil, errors.New("в файле неверная яркость фона")
	}
	imgs := map[string][]byte{}
	for k, enc := range l.Images {
		limit, ok := imageLimits[k]
		if !ok {
			return l, nil, errors.New("в файле неизвестный тип картинки")
		}
		if len(enc) > limit*4/3+8 {
			return l, nil, errors.New("картинка в файле слишком большая")
		}
		b, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			return l, nil, errors.New("картинка в файле повреждена")
		}
		if err := checkImage(k, b); err != nil {
			return l, nil, err
		}
		imgs[k] = b
	}
	l.Images = nil
	return l, imgs, nil
}

// applyLook заменяет оформление. all=false: только ник, статус и три картинки профиля (так берётся чужая визитка).
func (s *Store) applyLook(l Look, imgs map[string][]byte, all bool) error {
	for _, k := range imageKinds {
		if k == "client" && !all {
			continue
		}
		if b, ok := imgs[k]; ok {
			if err := os.WriteFile(s.imagePath(k), b, 0o600); err != nil {
				return err
			}
		} else if err := os.Remove(s.imagePath(k)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return s.Update(func(c *Config) {
		c.NameColor, c.Status = l.NameColor, l.Status
		if all {
			c.Font = l.Font
			if l.ClientOpacity != 0 {
				c.ClientOpacity = l.ClientOpacity
			}
		}
	})
}

// ---- наборы оформления

var presetNameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,29}$`)

const maxPresets = 20

type PresetInfo struct {
	Name      string   `json:"name"`
	NameColor string   `json:"nameColor"`
	Font      string   `json:"font"`
	Status    string   `json:"status"`
	Images    []string `json:"images"`
}

type presetFile struct {
	Name   string   `json:"name"`
	Look   Look     `json:"look"`
	Images []string `json:"images"`
}

func (s *Store) presetBase(name string) string {
	sum := sha256.Sum256([]byte(name))
	return filepath.Join(s.Dir, "presets", hex.EncodeToString(sum[:6]))
}

func (s *Store) PresetList() []PresetInfo {
	out := []PresetInfo{}
	files, _ := filepath.Glob(filepath.Join(s.Dir, "presets", "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		var p presetFile
		if err != nil || json.Unmarshal(b, &p) != nil || !presetNameRe.MatchString(p.Name) {
			continue
		}
		out = append(out, PresetInfo{p.Name, p.Look.NameColor, p.Look.Font, p.Look.Status, p.Images})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Store) PresetSave(name string) error {
	if !presetNameRe.MatchString(name) {
		return errors.New("название набора: буквы, цифры, пробел, точка, дефис, до 30 знаков")
	}
	base := s.presetBase(name)
	if _, err := os.Stat(base + ".json"); err != nil && len(s.PresetList()) >= maxPresets {
		return errors.New("можно хранить не больше 20 наборов")
	}
	if err := os.MkdirAll(filepath.Dir(base), 0o700); err != nil {
		return err
	}
	l := s.currentLook()
	l.Images = nil
	p := presetFile{Name: name, Look: l, Images: []string{}}
	for _, k := range imageKinds {
		path := base + "." + k + ".img"
		if b := s.LocalImage(k); b != nil {
			if err := os.WriteFile(path, b, 0o600); err != nil {
				return err
			}
			p.Images = append(p.Images, k)
		} else {
			_ = os.Remove(path)
		}
	}
	j, _ := json.Marshal(p)
	return os.WriteFile(base+".json", j, 0o600)
}

func (s *Store) PresetApply(name string) error {
	base := s.presetBase(name)
	b, err := os.ReadFile(base + ".json")
	var p presetFile
	if err != nil || json.Unmarshal(b, &p) != nil || p.Name != name {
		return errors.New("набор не найден")
	}
	l := p.Look
	if l.Format != lookFormat || (l.NameColor != "" && !colorRe.MatchString(l.NameColor)) || !validFont(l.Font) || !validStatus(l.Status) {
		return errors.New("набор повреждён")
	}
	imgs := map[string][]byte{}
	for _, k := range p.Images {
		if !slices.Contains(imageKinds, k) {
			continue
		}
		if b, err := os.ReadFile(base + "." + k + ".img"); err == nil && checkImage(k, b) == nil {
			imgs[k] = b
		}
	}
	return s.applyLook(l, imgs, true)
}

func (s *Store) PresetDelete(name string) error {
	base := s.presetBase(name)
	if _, err := os.Stat(base + ".json"); err != nil {
		return errors.New("набор не найден")
	}
	for _, k := range imageKinds {
		_ = os.Remove(base + "." + k + ".img")
	}
	return os.Remove(base + ".json")
}

// ---- визитка: берём оформление другого пользователя мода

func (a *App) takeCard(ctx context.Context, link string) error {
	id, err := resolveProfile(ctx, a.cloud.http, link)
	if err != nil {
		return err
	}
	a.cloud.Forget(id)
	r, err := a.cloud.Profiles(ctx, []string{id})
	if err != nil {
		return err
	}
	p := r[id]
	if p == nil || (p.NameColor == "" && p.Background == 0 && p.Frame == 0 && p.Banner == 0 && p.Status == "") {
		return errors.New("у этого человека нет опубликованного оформления")
	}
	l := Look{Format: lookFormat, Version: 1}
	if colorRe.MatchString(p.NameColor) {
		l.NameColor = p.NameColor
	}
	if validStatus(p.Status) {
		l.Status = p.Status
	}
	imgs := map[string][]byte{}
	for _, it := range []struct {
		kind string
		v    int64
	}{{"background", p.Background}, {"frame", p.Frame}, {"banner", p.Banner}} {
		if it.v <= 0 {
			continue
		}
		b, err := a.cloud.Image(ctx, id, it.kind, it.v)
		if err != nil {
			return err
		}
		imgs[it.kind] = b
	}
	return a.store.applyLook(l, imgs, false)
}
