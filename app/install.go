package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// С этим файлом Steam сам открывает отладочный порт 8080 при обычном запуске.
const debugFile = ".cef-enable-remote-debugging"

func copyFile(src, dst string) error {
	if a, err := os.Stat(src); err != nil {
		return err
	} else if b, err := os.Stat(dst); err == nil && os.SameFile(a, b) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func install(s *Store, steamDir, self, target string, autostart func(string) error) error {
	flag := filepath.Join(steamDir, debugFile)
	owns := s.Get().OwnsDebugFile
	f, err := os.OpenFile(flag, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	switch {
	case err == nil:
		f.Close()
		owns = true
	case errors.Is(err, os.ErrExist):
		// Файл уже создан другой программой — при удалении мода его не трогаем.
	default:
		return errors.New("не удалось записать в папку Steam. Запустите установку от имени администратора: " + err.Error())
	}
	// Запоминаем сразу, чтобы удаление работало даже после сбоя на следующих шагах.
	if err := s.Update(func(c *Config) { c.OwnsDebugFile, c.DebugPort = owns, 8080 }); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	if err := copyFile(self, target); err != nil {
		return err
	}
	if err := autostart(target); err != nil {
		return err
	}
	return s.Update(func(c *Config) { c.Installed = true })
}

// uninstall убирает автозапуск и включение отладки; настройки и картинки остаются.
func uninstall(s *Store, steamDir string, autostart func(string) error) error {
	if err := autostart(""); err != nil {
		return err
	}
	if s.Get().OwnsDebugFile {
		if err := os.Remove(filepath.Join(steamDir, debugFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return s.Update(func(c *Config) { c.Installed, c.OwnsDebugFile = false, false })
}
