package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Goal — личная цель. Хранится только на вашем компьютере.
type Goal struct {
	ID       int64  `json:"id"`
	Text     string `json:"text"`
	Target   int    `json:"target"`
	Progress int    `json:"progress"`
	Done     bool   `json:"done"`
	Created  string `json:"created"`
	DoneAt   string `json:"doneAt,omitempty"`
}

const maxGoals = 40

type goalStore struct {
	mu sync.Mutex
}

func goalsPath(dir string) string { return filepath.Join(dir, "goals.json") }

func loadGoals(dir string) []Goal {
	b, err := os.ReadFile(goalsPath(dir))
	if err != nil {
		return []Goal{}
	}
	var g []Goal
	if json.Unmarshal(b, &g) != nil {
		return []Goal{}
	}
	out := make([]Goal, 0, len(g))
	for _, x := range g {
		if x.Text == "" || utf8.RuneCountInString(x.Text) > 100 || x.Target < 1 || x.Target > 9999 || x.Progress < 0 || x.Progress > x.Target || len(out) >= maxGoals {
			continue
		}
		out = append(out, x)
	}
	return out
}

func saveGoals(dir string, g []Goal) error {
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	tmp := goalsPath(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, goalsPath(dir))
}

type goalAction struct {
	Action string `json:"action"`
	ID     int64  `json:"id"`
	Text   string `json:"text"`
	Target int    `json:"target"`
	Delta  int    `json:"delta"`
}

// applyGoal выполняет действие над списком и возвращает новый список. Время передаётся снаружи, чтобы проверять тестами.
func applyGoal(g []Goal, in goalAction, now time.Time) ([]Goal, error) {
	day := now.Format("2006-01-02")
	switch in.Action {
	case "add":
		text := strings.TrimSpace(in.Text)
		if text == "" || utf8.RuneCountInString(text) > 100 {
			return g, errors.New("опишите цель, до 100 знаков")
		}
		for _, r := range text {
			if r < 32 || r == 127 {
				return g, errors.New("в тексте цели есть служебные символы")
			}
		}
		if in.Target == 0 {
			in.Target = 1
		}
		if in.Target < 1 || in.Target > 9999 {
			return g, errors.New("шагов в цели от 1 до 9999")
		}
		if len(g) >= maxGoals {
			return g, errors.New("слишком много целей, удалите ненужные")
		}
		return append([]Goal{{ID: now.UnixNano(), Text: text, Target: in.Target, Created: day}}, g...), nil
	case "progress", "done", "delete", "reopen":
		for i := range g {
			if g[i].ID != in.ID {
				continue
			}
			switch in.Action {
			case "progress":
				if in.Delta < -9999 || in.Delta > 9999 || in.Delta == 0 {
					return g, errors.New("неверный шаг")
				}
				g[i].Progress = min(g[i].Target, max(0, g[i].Progress+in.Delta))
				g[i].Done = g[i].Progress >= g[i].Target
			case "done":
				g[i].Progress, g[i].Done = g[i].Target, true
			case "reopen":
				g[i].Done = false
				if g[i].Progress >= g[i].Target {
					g[i].Progress = max(0, g[i].Target-1)
				}
			case "delete":
				return append(g[:i:i], g[i+1:]...), nil
			}
			if g[i].Done && g[i].DoneAt == "" {
				g[i].DoneAt = day
			} else if !g[i].Done {
				g[i].DoneAt = ""
			}
			return g, nil
		}
		return g, errors.New("такой цели нет")
	}
	return g, errors.New("неизвестное действие")
}
