package main

import (
	"errors"
	"math"
	"regexp"
	"slices"
)

// Setting описывает одну настройку плагина (поле "settings" в plugin.json).
type Setting struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Hint    string   `json:"hint"`
	Type    string   `json:"type"` // number, bool, text, select
	Default any      `json:"default"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Step    *float64 `json:"step"`
	Options []string `json:"options"`
}

var settingKeyRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,40}$`)

func validSettings(in []Setting) []Setting {
	out := []Setting{}
	for _, d := range in {
		if !settingKeyRe.MatchString(d.Key) || len(out) >= 20 || !slices.Contains([]string{"number", "bool", "text", "select"}, d.Type) {
			continue
		}
		if d.Type == "select" && (len(d.Options) == 0 || len(d.Options) > 30) {
			continue
		}
		d.Label, d.Hint = cut(d.Label, 80), cut(d.Hint, 200)
		if d.Label == "" {
			d.Label = d.Key
		}
		if v, ok := coerce(d, d.Default); ok {
			d.Default = v
		} else {
			d.Default = zeroValue(d)
		}
		out = append(out, d)
	}
	return out
}

func zeroValue(d Setting) any {
	switch d.Type {
	case "number":
		if d.Min != nil {
			return *d.Min
		}
		return 0.0
	case "bool":
		return false
	case "select":
		return d.Options[0]
	}
	return ""
}

// coerce проверяет тип значения и подгоняет число под min/max.
func coerce(d Setting, v any) (any, bool) {
	switch d.Type {
	case "number":
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		if d.Min != nil && f < *d.Min {
			f = *d.Min
		}
		if d.Max != nil && f > *d.Max {
			f = *d.Max
		}
		return f, true
	case "bool":
		b, ok := v.(bool)
		return b, ok
	case "text":
		s, ok := v.(string)
		return s, ok && len([]rune(s)) <= 200
	case "select":
		s, ok := v.(string)
		return s, ok && slices.Contains(d.Options, s)
	}
	return nil, false
}

// sanitizeSettings оставляет только известные ключи с правильными типами.
func sanitizeSettings(defs []Setting, in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, d := range defs {
		v, ok := in[d.Key]
		if !ok {
			continue
		}
		c, ok := coerce(d, v)
		if !ok {
			return nil, errors.New("неверное значение: " + d.Label)
		}
		out[d.Key] = c
	}
	return out, nil
}

// effectiveSettings — значения по умолчанию, поверх них сохранённые.
func effectiveSettings(p Plugin, cfg Config) map[string]any {
	out := map[string]any{}
	for _, d := range p.Settings {
		out[d.Key] = d.Default
		if v, ok := cfg.PluginSettings[p.ID][d.Key]; ok {
			if c, ok := coerce(d, v); ok {
				out[d.Key] = c
			}
		}
	}
	return out
}
