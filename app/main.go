package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "0.17.0"

type instance struct {
	Port    int    `json:"port"`
	Key     string `json:"key"`
	Version string `json:"version"`
}

// showRunning открывает окно уже запущенной копии. Старую версию просит выключиться.
func showRunning(path string, background bool) bool {
	b, err := os.ReadFile(path)
	var in instance
	if err != nil || json.Unmarshal(b, &in) != nil || in.Port == 0 {
		return false
	}
	action := "ping"
	if in.Version != version {
		action = "quit"
	} else if !background {
		action = "show"
	}
	req, err := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/%s", in.Port, action), strings.NewReader(""))
	if err != nil {
		return false
	}
	req.Header.Set("X-Key", in.Key)
	res, err := localHTTP.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	if action == "quit" {
		time.Sleep(3 * time.Second)
		return false
	}
	// 404 на ping тоже означает, что копия работает.
	return res.StatusCode == 200
}

func run() error {
	dir := os.Getenv("STEAMSKIN_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(base, "SteamSkin")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	instPath := filepath.Join(dir, "instance.json")
	background := len(os.Args) > 1 && os.Args[1] == "--background"
	if showRunning(instPath, background) {
		return nil
	}
	if f, err := os.OpenFile(filepath.Join(dir, "steamskin.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
		defer f.Close()
		log.SetOutput(f)
	}
	store, err := OpenStore(dir)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cloud := NewCloud(store)
	app := &App{store: store, cloud: cloud, engine: NewEngine(store, cloud),
		port: l.Addr().(*net.TCPAddr).Port, key: randomHex(), quit: cancel}
	app.engine.onQuest = app.quest
	app.engine.cmdHook = app.pageCommand
	b, _ := json.Marshal(instance{app.port, app.key, version})
	if err := os.WriteFile(instPath, b, 0o600); err != nil {
		return err
	}
	defer os.Remove(instPath)

	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(l); err != http.ErrServerClosed {
			log.Print(err)
			cancel()
		}
	}()
	app.engine.openPanel = app.openPanel
	if !background && os.Getenv("STEAMSKIN_NO_WINDOW") == "" {
		go app.welcome()
	}
	app.engine.Run(ctx)
	shut, c2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer c2()
	return srv.Shutdown(shut)
}

// welcome выполняется при запуске программы вручную: показывает лаунчер.
func (a *App) welcome() {
	// Если включён обычный ярлык, обновляем установленную копию до этой версии.
	if a.store.Get().Installed {
		if err := a.install(); err != nil {
			log.Print(err)
		}
	}
	if err := openWindow(a.url()); err != nil {
		showError(err.Error())
		a.quit()
	}
}

func (a *App) install() error {
	steam, err := findSteam()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return install(a.store, filepath.Dir(steam), self, installPath(), setAutostart)
}

func main() {
	if err := run(); err != nil {
		log.Print(err)
		showError(err.Error())
		os.Exit(1)
	}
}
