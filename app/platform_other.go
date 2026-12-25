//go:build !windows

// Заглушки: приложение рассчитано на Windows, эта сборка нужна для тестов.
package main

import (
	"errors"
	"fmt"
	"os"
)

var errWindowsOnly = errors.New("доступно только в Windows")

func openBrowser(u string) error { fmt.Println(u); return nil }
func openWindow(u string) error  { fmt.Println(u); return nil }
func openFolder(string) error    { return errWindowsOnly }
func restartSteam(int) error     { return errWindowsOnly }
func showError(msg string)       { fmt.Fprintln(os.Stderr, msg) }

func steamRunning() bool         { return false }
func showSteam() error           { fmt.Println("SHOW"); return nil }
func setAutostart(string) error  { return errWindowsOnly }
func installPath() string        { return "" }
func findSteam() (string, error) { return "", errWindowsOnly }
func openInSteam(u string) error { fmt.Println("OPEN", u); return nil }
