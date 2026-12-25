package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// QuestTask — задание дня.
type QuestTask struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Reward int    `json:"reward"`
	Done   bool   `json:"done"`
}

// ShopEntry — предмет в магазине.
type ShopEntry struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Price int    `json:"price"`
	Owned bool   `json:"owned"`
}

// QuestWeek — прогресс недельного сундука.
type QuestWeek struct {
	Days    int  `json:"days"`
	Need    int  `json:"need"`
	Claimed bool `json:"claimed"`
}

// ChestDrop — что выпало из сундука.
type ChestDrop struct {
	Kind   string `json:"kind"`
	Points int    `json:"points,omitempty"`
	Item   string `json:"item,omitempty"`
	Name   string `json:"name,omitempty"`
}

// QuestState — баллы, задания дня и магазин.
type QuestState struct {
	Points      int         `json:"points"`
	Streak      int         `json:"streak"`
	Day         string      `json:"day"`
	Tasks       []QuestTask `json:"tasks"`
	AllBonus    int         `json:"allBonus"`
	AllDone     bool        `json:"allDone"`
	LoginDone   bool        `json:"loginDone"`
	AnnivReward int         `json:"anniversaryReward"`
	Anniv       []int       `json:"anniv"`
	Week        QuestWeek   `json:"week"`
	Shop        []ShopEntry `json:"shop"`
}

type questCache struct {
	mu  sync.Mutex
	st  *QuestState
	at  time.Time
	api string
}

func (c *Cloud) questCall(ctx context.Context, method, path string, body any) (*QuestState, error) {
	st, _, err := c.questCallDrop(ctx, method, path, body)
	return st, err
}

func (c *Cloud) questCallDrop(ctx context.Context, method, path string, body any) (*QuestState, *ChestDrop, error) {
	var j []byte
	if body != nil {
		j, _ = json.Marshal(body)
	}
	b, err := c.do(ctx, method, path, j, true, 256<<10)
	if err != nil {
		return nil, nil, err
	}
	var st QuestState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, nil, errors.New("неверный ответ сервера")
	}
	var wrap struct {
		Chest *ChestDrop `json:"chest"`
	}
	_ = json.Unmarshal(b, &wrap)
	var drop *ChestDrop
	if c := wrap.Chest; c != nil {
		switch {
		case c.Kind == "points" && c.Points > 0 && c.Points <= 1000:
			drop = &ChestDrop{Kind: "points", Points: c.Points}
		case c.Kind == "item" && validShop("background", c.Item) || c.Kind == "item" && validShop("frame", c.Item) || c.Kind == "item" && validShop("gradient", c.Item):
			drop = &ChestDrop{Kind: "item", Item: c.Item, Name: cut(c.Name, 60)}
		}
	}
	var clean []ShopEntry
	for _, it := range st.Shop {
		if validShop(it.Kind, it.ID) && it.ID != "" {
			it.Name = cut(it.Name, 60)
			clean = append(clean, it)
		}
	}
	st.Shop = clean
	if len(st.Tasks) > 5 {
		st.Tasks = st.Tasks[:5]
	}
	for i := range st.Tasks {
		st.Tasks[i].Title = cut(st.Tasks[i].Title, 80)
	}
	if st.Week.Need < 1 || st.Week.Need > 7 {
		st.Week.Need = 5
	}
	return &st, drop, nil
}

func (c *Cloud) QuestState(ctx context.Context) (*QuestState, error) {
	return c.questCall(ctx, "GET", "/v1/me/quests", nil)
}

func (c *Cloud) QuestClaim(ctx context.Context, task string, year int) (*QuestState, error) {
	return c.questCall(ctx, "POST", "/v1/me/quests", map[string]any{"task": task, "year": year})
}

// ChestOpen открывает недельный сундук.
func (c *Cloud) ChestOpen(ctx context.Context) (*QuestState, *ChestDrop, error) {
	st, drop, err := c.questCallDrop(ctx, "POST", "/v1/me/chest", map[string]bool{})
	if err == nil && drop == nil {
		return nil, nil, errors.New("неверный ответ сервера")
	}
	return st, drop, err
}

func (c *Cloud) ShopBuy(ctx context.Context, item string) (*QuestState, error) {
	return c.questCall(ctx, "POST", "/v1/me/shop/buy", map[string]string{"item": item})
}

// AdminPoints начисляет или списывает баллы (только администратор).
func (c *Cloud) AdminPoints(ctx context.Context, id string, amount int) error {
	j, _ := json.Marshal(map[string]any{"id": id, "amount": amount})
	_, err := c.do(ctx, "POST", "/v1/me/admin/points", j, true, 4096)
	return err
}

// Quests возвращает состояние баллов. При первом обращении за день сам забирает ежедневный бонус.
func (a *App) Quests(ctx context.Context, force bool) (*QuestState, error) {
	cfg := a.store.Get()
	if cfg.Token == "" || cfg.APIURL == "" {
		return nil, errors.New("войдите через Steam в «Настройках», чтобы получать баллы")
	}
	q := &a.quests
	q.mu.Lock()
	if !force && q.st != nil && q.api == cfg.APIURL && time.Since(q.at) < 2*time.Minute {
		st := *q.st
		q.mu.Unlock()
		return &st, nil
	}
	q.mu.Unlock()
	st, err := a.cloud.QuestState(ctx)
	if err != nil {
		return nil, err
	}
	if !st.LoginDone {
		if s2, err := a.cloud.QuestClaim(ctx, "login", 0); err == nil {
			st = s2
		}
	}
	q.mu.Lock()
	q.st, q.at, q.api = st, time.Now(), cfg.APIURL
	q.mu.Unlock()
	return st, nil
}

func (a *App) questSet(st *QuestState) {
	a.quests.mu.Lock()
	a.quests.st, a.quests.at, a.quests.api = st, time.Now(), a.store.Get().APIURL
	a.quests.mu.Unlock()
}

// quest сообщает серверу о выполненном действии. Если такого задания сегодня нет, ничего не происходит.
func (a *App) quest(task string) {
	cfg := a.store.Get()
	if cfg.Token == "" || cfg.APIURL == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		st, err := a.Quests(ctx, false)
		if err != nil {
			return
		}
		for _, t := range st.Tasks {
			if t.ID == task && !t.Done {
				if s2, err := a.cloud.QuestClaim(ctx, task, 0); err == nil {
					a.questSet(s2)
				}
				return
			}
		}
	}()
}
