package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c
}

func system32(name string) string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", name)
}

func openBrowser(u string) error {
	return exec.Command(system32("rundll32.exe"), "url.dll,FileProtocolHandler", u).Start()
}

// openWindow открывает интерфейс отдельным окном через Edge (есть в Windows 10/11).
func openWindow(u string) error {
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		p := filepath.Join(os.Getenv(env), "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(p); os.Getenv(env) != "" && err == nil {
			return exec.Command(p, "--app="+u, "--window-size=900,620").Start()
		}
	}
	return openBrowser(u)
}

func openFolder(p string) error {
	return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), p).Start()
}

func regString(root syscall.Handle, path, name string) string {
	p, _ := syscall.UTF16PtrFromString(path)
	n, _ := syscall.UTF16PtrFromString(name)
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	var buf [1024]uint16
	size := uint32(len(buf) * 2)
	var typ uint32
	if syscall.RegQueryValueEx(h, n, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil || typ != syscall.REG_SZ {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

func findSteam() (string, error) {
	candidates := []string{
		regString(syscall.HKEY_CURRENT_USER, `Software\Valve\Steam`, "SteamExe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam", "steam.exe"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if _, err := os.Stat(p); err == nil && strings.EqualFold(filepath.Base(p), "steam.exe") {
			return p, nil
		}
	}
	return "", errors.New("не найден steam.exe")
}

func steamRunning() bool {
	out, err := hidden(system32("tasklist.exe"), "/FI", "IMAGENAME eq steam.exe", "/NH", "/FO", "CSV").Output()
	return err == nil && strings.Contains(strings.ToLower(string(out)), `"steam.exe"`)
}

func restartSteam(port int) error {
	exe, err := findSteam()
	if err != nil {
		return err
	}
	if steamRunning() {
		if err := exec.Command(exe, "-shutdown").Start(); err != nil {
			return err
		}
		for i := 0; i < 60 && steamRunning(); i++ {
			time.Sleep(500 * time.Millisecond)
		}
		if steamRunning() {
			return errors.New("Steam не закрылся. Закройте его вручную (Steam → Выход) и нажмите ещё раз")
		}
	}
	args := []string{"-cef-enable-debugging"}
	// 8080 — порт по умолчанию, дополнительный параметр нужен только для другого.
	if port != 8080 {
		args = append(args, "-devtools-port", strconv.Itoa(port))
	}
	c := exec.Command(exe, args...)
	c.Dir = filepath.Dir(exe)
	return c.Start()
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// setAutostart включает запуск мода вместе с Windows; пустой путь — выключает.
func setAutostart(exe string) error {
	reg := system32("reg.exe")
	if exe == "" {
		if hidden(reg, "query", runKey, "/v", "SteamSkin").Run() != nil {
			return nil
		}
		return hidden(reg, "delete", runKey, "/v", "SteamSkin", "/f").Run()
	}
	return hidden(reg, "add", runKey, "/v", "SteamSkin", "/t", "REG_SZ", "/d", `"`+exe+`" --background`, "/f").Run()
}

func installPath() string {
	return filepath.Join(os.Getenv("LocalAppData"), "SteamSkin", "SteamSkin.exe")
}

// openInSteam открывает адрес во встроенном браузере Steam.
func openInSteam(u string) error {
	exe, err := findSteam()
	if err != nil {
		return err
	}
	return exec.Command(exe, "steam://openurl/"+u).Start()
}

// showSteam выводит окно уже запущенного Steam на передний план.
func showSteam() error {
	exe, err := findSteam()
	if err != nil {
		return err
	}
	return exec.Command(exe, "steam://open/main").Start()
}

func showError(msg string) {
	box := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(msg)
	c, _ := syscall.UTF16PtrFromString("SteamSkin")
	box.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
