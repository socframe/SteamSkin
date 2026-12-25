package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed catalog.json
var builtinCatalog []byte

type CatalogItem struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Author      string            `json:"author"`
	Description string            `json:"description"`
	Matches     []string          `json:"matches"`
	Source      string            `json:"source"`
	Files       map[string]string `json:"files,omitempty"`
}

type catalogCache struct {
	mu    sync.Mutex
	api   string
	at    time.Time
	items []CatalogItem
}

var fileNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

const packageLimit = 2 << 20

func clean(item CatalogItem, source string) (CatalogItem, bool) {
	if !pluginIDRe.MatchString(item.ID) {
		return item, false
	}
	item.Name, item.Version, item.Author, item.Description = cut(item.Name, 48), cut(item.Version, 16), cut(item.Author, 48), cut(item.Description, 200)
	if item.Name == "" {
		item.Name = item.ID
	}
	if len(item.Matches) > 10 {
		item.Matches = item.Matches[:10]
	}
	for i := range item.Matches {
		item.Matches[i] = cut(item.Matches[i], 200)
	}
	item.Source = source
	return item, true
}

// catalogItems: встроенные плагины и плагины с сервера; серверный с тем же именем главнее.
func (a *App) catalogItems(ctx context.Context) []CatalogItem {
	var builtin []CatalogItem
	_ = json.Unmarshal(builtinCatalog, &builtin)
	api := a.store.Get().APIURL
	a.catalog.mu.Lock()
	defer a.catalog.mu.Unlock()
	if api != a.catalog.api || time.Since(a.catalog.at) > 5*time.Minute {
		a.catalog.api, a.catalog.at, a.catalog.items = api, time.Now(), nil
		if api != "" {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			var r struct {
				Plugins []CatalogItem `json:"plugins"`
			}
			if b, err := a.cloud.do(ctx, "GET", "/v1/catalog", nil, false, 256<<10); err == nil && json.Unmarshal(b, &r) == nil {
				for _, it := range r.Plugins {
					if it, ok := clean(it, "server"); ok && len(a.catalog.items) < 100 {
						it.Files = nil
						a.catalog.items = append(a.catalog.items, it)
					}
				}
			}
		}
	}
	out := slices.Clone(a.catalog.items)
	for _, it := range builtin {
		if it, ok := clean(it, "builtin"); ok && !slices.ContainsFunc(out, func(o CatalogItem) bool { return o.ID == it.ID }) {
			out = append(out, it)
		}
	}
	return out
}

func (a *App) CatalogList(ctx context.Context) []CatalogItem {
	items := a.catalogItems(ctx)
	for i := range items {
		items[i].Files = nil
	}
	return items
}

func (a *App) InstallFromCatalog(ctx context.Context, id string) error {
	var item *CatalogItem
	items := a.catalogItems(ctx)
	for i := range items {
		if items[i].ID == id {
			item = &items[i]
		}
	}
	if item == nil {
		return errors.New("такого плагина нет в каталоге")
	}
	files := item.Files
	if item.Source == "server" {
		b, err := a.cloud.do(ctx, "GET", "/v1/catalog/"+id, nil, false, 4<<20)
		if err != nil {
			return err
		}
		var r struct {
			Files map[string]string `json:"files"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return errors.New("неверный ответ сервера")
		}
		files = r.Files
	}
	return writePlugin(filepath.Join(a.store.Dir, "plugins"), id, files)
}

// writePlugin проверяет пакет плагина и записывает его в папку плагинов.
// Файлы из каталога считаются недоверенными: никаких вложенных путей и больших файлов.
func writePlugin(root, id string, files map[string]string) error {
	if !pluginIDRe.MatchString(id) {
		return errors.New("неверный идентификатор плагина")
	}
	if len(files) == 0 || len(files) > 12 {
		return errors.New("в плагине должно быть от 1 до 12 файлов")
	}
	total := 0
	for name, body := range files {
		if !fileNameRe.MatchString(name) || name == "." || name == ".." {
			return errors.New("недопустимое имя файла: " + name)
		}
		if total += len(body); len(body) > pluginFileLimit || total > packageLimit {
			return errors.New("плагин слишком большой")
		}
	}
	var meta Plugin
	if err := json.Unmarshal([]byte(strings.TrimPrefix(files["plugin.json"], "\ufeff")), &meta); err != nil || len(meta.Matches) == 0 {
		return errors.New("в плагине нет корректного plugin.json")
	}
	for _, ref := range []string{meta.JSFile, meta.CSSFile} {
		if _, ok := files[ref]; ref != "" && !ok {
			return errors.New("plugin.json ссылается на отсутствующий файл " + ref)
		}
	}
	dest := filepath.Join(root, id)
	if st, err := os.Lstat(dest); err == nil && !st.IsDir() {
		return errors.New("на месте плагина лежит не папка")
	}
	salt := make([]byte, 6)
	_, _ = rand.Read(salt)
	tmp := filepath.Join(root, ".tmp-"+hex.EncodeToString(salt))
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(body), 0o600); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func removePlugin(root, id string) error {
	if !pluginIDRe.MatchString(id) {
		return errors.New("неверный идентификатор плагина")
	}
	dest := filepath.Join(root, id)
	if st, err := os.Lstat(dest); err != nil || !st.IsDir() {
		return errors.New("плагин не установлен")
	}
	return os.RemoveAll(dest)
}
