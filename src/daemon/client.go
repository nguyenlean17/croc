package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	Address string
	token   string
}

type Status struct {
	MaxConcurrent int           `json:"max_concurrent"`
	Counts        map[State]int `json:"counts"`
}

func validAddress(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	n, e := strconv.ParseUint(port, 10, 16)
	return err == nil && host == "127.0.0.1" && e == nil && n > 0
}

func Connect() (*Client, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	addr, err := os.ReadFile(filepath.Join(dir, "address"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("daemon is not running, use croc daemon start")
	}
	if err != nil {
		return nil, err
	}
	if !validAddress(string(addr)) {
		return nil, errors.New("invalid local daemon address")
	}
	token, err := os.ReadFile(filepath.Join(dir, "token"))
	if err != nil {
		return nil, err
	}
	return &Client{string(addr), string(token)}, nil
}

var localHTTP = &http.Client{
	Timeout:       8 * time.Second,
	Transport:     &http.Transport{IdleConnTimeout: 15 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (c *Client) request(ctx context.Context, method, path string, data, out any) error {
	var buf bytes.Buffer
	if data != nil {
		if err := json.NewEncoder(&buf).Encode(data); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+c.Address+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := localHTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		var msg struct{ Error string }
		if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&msg) == nil && msg.Error != "" {
			return errors.New(msg.Error)
		}
		return errors.New(res.Status)
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	var status Status
	err := c.request(ctx, "GET", "/status", nil, &status)
	return status, err
}

func (c *Client) Enqueue(ctx context.Context, tr Transfer) (Job, error) {
	var j Job
	err := c.request(ctx, "POST", "/jobs", tr, &j)
	return j, err
}

func (c *Client) Jobs(ctx context.Context, history bool) ([]Job, error) {
	path := "/jobs"
	if history {
		path = "/history"
	}
	var jobs []Job
	err := c.request(ctx, "GET", path, nil, &jobs)
	return jobs, err
}

func (c *Client) Change(ctx context.Context, id, action string) error {
	if id == "" || strings.ContainsAny(id, "./?#%\\") {
		return errors.New("invalid job ID")
	}
	switch action {
	case "pause", "resume", "cancel":
		return c.request(ctx, "POST", "/jobs/"+id+"/"+action, nil, nil)
	default:
		return fmt.Errorf("invalid action %q", action)
	}
}

func (c *Client) Stop(ctx context.Context) error {
	if err := c.request(ctx, "POST", "/stop", nil, nil); err != nil {
		return err
	}
	// Wait on the instance lock, not on a file being removed. Repeated
	// reads can prevent deleting the token and address files on Windows.
	dir, err := configDir()
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for {
		if lockStore(lock) == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
