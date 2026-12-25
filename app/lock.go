package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"
)

const lockIter = 200_000

// lockFile хранит только соль и хэш пароля. Сам пароль нигде не сохраняется.
type lockFile struct {
	Salt string `json:"salt"`
	Hash string `json:"hash"`
	Iter int    `json:"iter"`
}

// lockState — замок на лаунчер. Он закрывает окно настроек и всё его управление; сам мод в Steam продолжает работать.
type lockState struct {
	mu       sync.Mutex
	unlocked bool
	fails    int
	blocks   int
	until    time.Time
}

func (a *App) lockPath() string { return filepath.Join(a.store.Dir, "lock.json") }

func (a *App) readLock() (lockFile, bool) {
	b, err := os.ReadFile(a.lockPath())
	if err != nil {
		return lockFile{}, false
	}
	var f lockFile
	if json.Unmarshal(b, &f) != nil || f.Salt == "" || f.Hash == "" || f.Iter < 1000 {
		return lockFile{}, false
	}
	return f, true
}

func (a *App) lockEnabled() bool { _, ok := a.readLock(); return ok }

// isLocked: замок включён и в этом запуске ещё не введён пароль.
func (a *App) isLocked() bool {
	if !a.lockEnabled() {
		return false
	}
	a.lock.mu.Lock()
	defer a.lock.mu.Unlock()
	return !a.lock.unlocked
}

func hashPassword(pw string, salt []byte, iter int) (string, error) {
	k, err := pbkdf2.Key(sha256.New, pw, salt, iter, 32)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(k), nil
}

func checkPasswordText(pw string) error {
	n := utf8.RuneCountInString(pw)
	if n < 4 {
		return errors.New("пароль должен быть не короче 4 знаков")
	}
	if n > 64 {
		return errors.New("пароль не длиннее 64 знаков")
	}
	return nil
}

// checkPassword проверяет пароль. После нескольких ошибок подряд попытки ненадолго блокируются.
func (a *App) checkPassword(pw string) error {
	f, ok := a.readLock()
	if !ok {
		return errors.New("замок не включён")
	}
	a.lock.mu.Lock()
	defer a.lock.mu.Unlock()
	if wait := time.Until(a.lock.until); wait > 0 {
		return fmt.Errorf("слишком много попыток, подождите %d с", int(wait.Seconds())+1)
	}
	salt, err := hex.DecodeString(f.Salt)
	if err != nil {
		return errors.New("файл замка повреждён")
	}
	got, err := hashPassword(pw, salt, f.Iter)
	if err != nil || subtle.ConstantTimeCompare([]byte(got), []byte(f.Hash)) != 1 {
		a.lock.fails++
		if a.lock.fails >= 5 {
			a.lock.fails = 0
			a.lock.blocks++
			d := 30 * time.Second << min(a.lock.blocks-1, 3)
			a.lock.until = time.Now().Add(d)
			return fmt.Errorf("неверный пароль, попытки закрыты на %d с", int(d.Seconds()))
		}
		return errors.New("неверный пароль")
	}
	a.lock.fails, a.lock.blocks = 0, 0
	return nil
}

func (a *App) setLock(pw string) error {
	if err := checkPasswordText(pw); err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	h, err := hashPassword(pw, salt, lockIter)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(lockFile{Salt: hex.EncodeToString(salt), Hash: h, Iter: lockIter})
	tmp := a.lockPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.lockPath())
}

func (a *App) removeLock() error {
	if err := os.Remove(a.lockPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
