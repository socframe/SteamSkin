package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Plugin struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	Author      string    `json:"author"`
	Description string    `json:"description"`
	Matches     []string  `json:"matches"`
	Settings    []Setting `json:"settings"`
	JSFile      string    `json:"js"`
	CSSFile     string    `json:"css"`
	Error       string    `json:"error,omitempty"`
	js, css     string
}

var pluginIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const pluginFileLimit = 1 << 20

func readPluginFile(dir, name string) (string, string) {
	if name == "" {
		return "", ""
	}
	if name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) || name == ".." {
		return "", "файл должен лежать прямо в папке плагина: " + name
	}
	p := filepath.Join(dir, name)
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > pluginFileLimit {
		return "", "не удалось прочитать (нет файла или больше 1 МБ): " + name
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err.Error()
	}
	return string(b), ""
}

func LoadPlugins(root string) []Plugin {
	list := []Plugin{}
	entries, err := os.ReadDir(root)
	if err != nil {
		return list
	}
	for _, e := range entries {
		if !e.IsDir() || !pluginIDRe.MatchString(e.Name()) {
			continue
		}
		dir := filepath.Join(root, e.Name())
		p := Plugin{}
		b, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
		if err == nil {
			// Блокнот Windows иногда добавляет BOM в начало файла.
			err = json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &p)
		}
		p.ID = e.Name()
		p.Error = ""
		if err != nil {
			p.Name, p.Error = p.ID, "ошибка в plugin.json: "+err.Error()
		} else {
			if p.Name == "" {
				p.Name = p.ID
			}
			var e1, e2 string
			p.js, e1 = readPluginFile(dir, p.JSFile)
			p.css, e2 = readPluginFile(dir, p.CSSFile)
			p.Error = strings.TrimSpace(e1 + " " + e2)
			p.Settings = validSettings(p.Settings)
			if len(p.Matches) == 0 {
				p.Error = "в plugin.json не заполнено поле matches"
			}
		}
		list = append(list, p)
	}
	return list
}

// glob поддерживает только символ «*».
func glob(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		i := strings.Index(s, part)
		if i < 0 {
			return false
		}
		s = s[i+len(part):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}

func (p Plugin) Matching(url string) bool {
	for _, m := range p.Matches {
		if glob(m, url) {
			return true
		}
	}
	return false
}
