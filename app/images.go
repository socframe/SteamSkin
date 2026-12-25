package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// client — фон самого Steam, он остаётся на компьютере и не публикуется.
var imageLimits = map[string]int{"background": 7 << 20, "frame": 1 << 20, "banner": 2 << 20, "client": 10 << 20}

var sharedKinds = []string{"background", "frame", "banner"}

// imageType определяет тип по содержимому, а не по имени или заголовкам.
func imageType(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

func checkImage(kind string, b []byte) error {
	limit, ok := imageLimits[kind]
	if !ok {
		return errors.New("неизвестный тип картинки")
	}
	if len(b) > limit {
		return fmt.Errorf("картинка слишком большая: можно не больше %d МБ", limit>>20)
	}
	if imageType(b) == "" {
		return errors.New("поддерживаются только PNG, JPG, GIF и WEBP")
	}
	return nil
}

func dataURL(b []byte) string {
	t := imageType(b)
	if t == "" {
		return ""
	}
	return "data:" + t + ";base64," + base64.StdEncoding.EncodeToString(b)
}

func (s *Store) imagePath(kind string) string { return filepath.Join(s.Dir, kind+".img") }

func (s *Store) LocalImage(kind string) []byte {
	b, err := os.ReadFile(s.imagePath(kind))
	if err != nil || checkImage(kind, b) != nil {
		return nil
	}
	return b
}
