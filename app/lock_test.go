package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: s}
	if a.lockEnabled() || a.isLocked() {
		t.Fatal("замок не должен быть включён сам")
	}
	if err := a.setLock("123"); err == nil {
		t.Error("короткий пароль принят")
	}
	if err := a.setLock(strings.Repeat("я", 65)); err == nil {
		t.Error("слишком длинный пароль принят")
	}
	if err := a.setLock("пароль-1"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(a.lockPath())
	if strings.Contains(string(raw), "пароль") {
		t.Error("пароль записан открытым текстом")
	}
	if !a.isLocked() {
		t.Error("после установки в новом запуске должно быть закрыто")
	}
	if err := a.checkPassword("не тот"); err == nil {
		t.Error("неверный пароль принят")
	}
	if err := a.checkPassword("пароль-1"); err != nil {
		t.Errorf("верный пароль не принят: %v", err)
	}
	// Пять ошибок подряд закрывают попытки, даже верный пароль в это время не принимается.
	for i := 0; i < 5; i++ {
		_ = a.checkPassword("x")
	}
	if err := a.checkPassword("пароль-1"); err == nil || !strings.Contains(err.Error(), "подождите") {
		t.Errorf("блокировка попыток не сработала: %v", err)
	}
	a.lock.mu.Lock()
	a.lock.until = time.Now().Add(-time.Second)
	a.lock.mu.Unlock()
	if err := a.checkPassword("пароль-1"); err != nil {
		t.Errorf("после паузы верный пароль должен приниматься: %v", err)
	}
	if err := a.removeLock(); err != nil || a.lockEnabled() {
		t.Error("замок не снялся")
	}
	if err := os.WriteFile(a.lockPath(), []byte("{мусор"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a.lockEnabled() {
		t.Error("повреждённый файл считается замком")
	}
}
