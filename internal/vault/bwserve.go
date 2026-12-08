package vault

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type BWServe struct {
	BaseURL string
	HTTP    *http.Client
	cmd     *exec.Cmd
	exited  chan struct{}
}

func StartBWServe(ctx context.Context) (*BWServe, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	var out bytes.Buffer
	cmd := exec.Command("bw", "serve", "--hostname", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start bw serve: %w", err)
	}
	c := &BWServe{BaseURL: fmt.Sprintf("http://127.0.0.1:%d", port), HTTP: http.DefaultClient, cmd: cmd, exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(c.exited)
	}()

	deadline := time.Now().Add(60 * time.Second)
	for {
		err := c.CheckUnlocked(ctx)
		if err == nil {
			return c, nil
		}
		var se *serveError
		if errors.As(err, &se) || time.Now().After(deadline) || ctx.Err() != nil {
			c.Close()
			return nil, err
		}
		select {
		case <-c.exited:
			return nil, fmt.Errorf("bw serve exited: %s", strings.TrimSpace(out.String()))
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (c *BWServe) Close() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		<-c.exited
	}
}

type serveError struct{ msg string }

func (e *serveError) Error() string { return "bw serve: " + e.msg }

type response struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (c *BWServe) do(ctx context.Context, method, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	var r response
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return &serveError{fmt.Sprintf("%s %s: HTTP %d: %v", method, path, res.StatusCode, err)}
	}
	if !r.Success {
		return &serveError{fmt.Sprintf("%s %s: %s", method, path, r.Message)}
	}
	if out != nil {
		return json.Unmarshal(r.Data, out)
	}
	return nil
}

func (c *BWServe) CheckUnlocked(ctx context.Context) error {
	var s struct {
		Template struct {
			Status string `json:"status"`
		} `json:"template"`
	}
	if err := c.do(ctx, http.MethodGet, "/status", &s); err != nil {
		return err
	}
	if s.Template.Status != "unlocked" {
		return &serveError{fmt.Sprintf("vault is %q; run `bw unlock` and export BW_SESSION", s.Template.Status)}
	}
	return nil
}

func (c *BWServe) List(ctx context.Context) ([]Item, error) {
	if err := c.do(ctx, http.MethodPost, "/sync", nil); err != nil {
		return nil, err
	}
	var l struct {
		Data []Item `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/list/object/items", &l); err != nil {
		return nil, err
	}
	return l.Data, nil
}

func (c *BWServe) Trash(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/object/item/"+url.PathEscape(id), nil)
}
