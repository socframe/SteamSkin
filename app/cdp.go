package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Target struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	URL   string `json:"url"`
	Title string `json:"title"`
	WS    string `json:"webSocketDebuggerUrl"`
}

var localHTTP = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}

func listTargets(port int) ([]Target, error) {
	res, err := localHTTP.Get(fmt.Sprintf("http://127.0.0.1:%d/json", port))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var t []Target
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&t); err != nil {
		return nil, errors.New("на отладочном порту отвечает не Steam")
	}
	return t, nil
}

type Session struct {
	ws *wsConn
	id int
}

func attach(port int, t Target) (*Session, error) {
	u, err := url.Parse(t.WS)
	if err != nil {
		return nil, err
	}
	// Подключаемся только к локальному порту, что бы ни было в ответе.
	u.Host = fmt.Sprintf("127.0.0.1:%d", port)
	ws, err := wsDial(u.String())
	if err != nil {
		return nil, err
	}
	return &Session{ws: ws}, nil
}

// Navigate открывает адрес в этой вкладке от имени браузера, а не скрипта страницы,
// поэтому страница не видит, куда её перевели.
func (s *Session) Navigate(url string) error {
	return s.call("Page.navigate", map[string]any{"url": url}, nil)
}

// Eval выполняет выражение на странице и разбирает результат в out.
func (s *Session) Eval(expr string, out any) error {
	return s.call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true}, out)
}

func (s *Session) call(method string, params map[string]any, out any) error {
	s.id++
	req, err := json.Marshal(map[string]any{"id": s.id, "method": method, "params": params})
	if err != nil {
		return err
	}
	s.ws.c.SetDeadline(time.Now().Add(8 * time.Second))
	if err := s.ws.write(1, req); err != nil {
		return err
	}
	for {
		b, err := s.ws.read()
		if err != nil {
			return err
		}
		var m struct {
			ID     int `json:"id"`
			Error  *struct{ Message string }
			Result struct {
				Result struct {
					Value json.RawMessage `json:"value"`
				} `json:"result"`
				ExceptionDetails *struct {
					Text      string
					Exception struct{ Description string }
				} `json:"exceptionDetails"`
			} `json:"result"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return err
		}
		if m.ID != s.id {
			continue
		}
		if m.Error != nil {
			return errors.New(m.Error.Message)
		}
		if d := m.Result.ExceptionDetails; d != nil {
			return &ScriptError{d.Text + " " + d.Exception.Description}
		}
		if out != nil && len(m.Result.Result.Value) > 0 {
			return json.Unmarshal(m.Result.Result.Value, out)
		}
		return nil
	}
}

type ScriptError struct{ msg string }

func (e *ScriptError) Error() string { return e.msg }
