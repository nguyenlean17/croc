package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

type testAPI struct {
	url, token string
	client     *http.Client
	stopped    context.Context
}

func startAPI(t *testing.T, s *Scheduler) testAPI {
	t.Helper()
	stopped, stop := context.WithCancel(t.Context())
	server, ln, err := ListenAPI("127.0.0.1:0", s, stop)
	check(t, err)
	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()
	t.Cleanup(func() {
		stop()
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
	name := filepath.Join(filepath.Dir(s.store.path), "token")
	info, err := os.Stat(name)
	check(t, err)
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("token is not private")
	}
	data, err := os.ReadFile(name)
	check(t, err)
	if len(data) < 20 {
		t.Fatal("short token")
	}
	return testAPI{"http://" + ln.Addr().String(), string(data), &http.Client{Timeout: 10 * time.Second}, stopped}
}

func (a testAPI) request(t *testing.T, method, path string, body any, status int, out any) {
	t.Helper()
	var data bytes.Buffer
	if body != nil {
		check(t, json.NewEncoder(&data).Encode(body))
	}
	req, err := http.NewRequestWithContext(t.Context(), method, a.url+path, &data)
	check(t, err)
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := a.client.Do(req)
	check(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	check(t, err)
	if res.StatusCode != status {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, res.StatusCode, status, b)
	}
	if out != nil {
		check(t, json.Unmarshal(b, out))
	}
}

func (a testAPI) submit(t *testing.T, tr Transfer) Job {
	t.Helper()
	var job Job
	a.request(t, "POST", "/jobs", tr, 201, &job)
	if job.ID == "" || job.Code == "" {
		t.Fatal("missing id or code")
	}
	return job
}

func TestAPIAccess(t *testing.T) {
	s, _ := openQueue(t, tempStore(t), 1)
	if _, ln, err := ListenAPI("0.0.0.0:0", s, nil); err == nil {
		ln.Close()
		t.Fatal("accepted public bind")
	}
	a := startAPI(t, s)
	for _, token := range []string{"", "wrong"} {
		bad := a
		bad.token = token
		bad.request(t, "GET", "/jobs", nil, 401, nil)
		bad.request(t, "POST", "/stop", nil, 401, nil)
		bad.request(t, "POST", "/jobs", Transfer{Direction: "send", Files: []string{"file"}}, 401, nil)
	}
	a.request(t, "POST", "/jobs", map[string]string{"state": "completed"}, 400, nil)
	a.request(t, "POST", "/jobs", Transfer{Direction: "recv"}, 400, nil)
	if a.stopped.Err() != nil || len(s.List()) != 0 {
		t.Fatal("unauthorized side effect")
	}
	a.request(t, "GET", "/status", nil, 200, nil)
	a.request(t, "POST", "/stop", nil, 202, nil)
	select {
	case <-a.stopped.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("stop callback not called")
	}
}

func TestAPIQueue(t *testing.T) {
	s, r := openQueue(t, tempStore(t), 2)
	a := startAPI(t, s)
	tr := Transfer{Direction: "send", Files: []string{"file"}}
	first := a.submit(t, tr)
	one := r.next(t)
	second := a.submit(t, tr)
	two := r.next(t)
	third := a.submit(t, tr)
	var jobs []Job
	a.request(t, "GET", "/jobs", nil, 200, &jobs)
	if len(jobs) != 3 || jobs[2].State != Queued || jobs[0].Code != "" || jobs[1].Code != "" {
		t.Fatal("incorrect queue snapshot")
	}
	a.request(t, "POST", "/jobs/"+first.ID+"/pause", nil, 204, nil)
	three := r.next(t)
	if one.ctx.Err() == nil || three.id != third.ID {
		t.Fatal("pause did not release slot")
	}
	a.request(t, "POST", "/jobs/"+first.ID+"/resume", nil, 204, nil)
	a.request(t, "POST", "/jobs/"+second.ID+"/cancel", nil, 204, nil)
	resumed := r.next(t)
	if resumed.id != first.ID || two.ctx.Err() == nil {
		t.Fatal("cancel or resume failed")
	}
	three.done <- nil
	resumed.done <- errors.New("failed transfer")
	awaitState(t, s, first.ID, Failed)
	awaitState(t, s, third.ID, Completed)
	a.request(t, "GET", "/history", nil, 200, &jobs)
	if len(jobs) != 3 || jobs[0].State != Failed || jobs[1].State != Canceled || jobs[2].State != Completed {
		t.Fatal("unexpected history")
	}
	a.request(t, "POST", "/jobs/"+third.ID+"/cancel", nil, 409, nil)
}
