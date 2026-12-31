package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServiceLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CROC_DAEMON_DIR", dir)
	var last string
	for range 3 {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		ready := make(chan string, 1)
		done := make(chan error, 1)
		go func() { done <- Serve(ctx, "127.0.0.1:0", 3, "", func(addr string) { ready <- addr }) }()
		select {
		case err := <-done:
			cancel()
			t.Fatalf("unexpected exit: %v", err)
		case <-ctx.Done():
			cancel()
			t.Fatal("startup timed out")
		case addr := <-ready:
			c, err := Connect()
			check(t, err)
			if c.Address != addr || c.token == last {
				t.Error("wrong endpoint or reused token")
			}
			last = c.token
			status, err := c.Status(ctx)
			check(t, err)
			if status.MaxConcurrent != 3 {
				t.Error("max concurrency lost")
			}
			if err := Serve(ctx, "127.0.0.1:0", 1, "", func(string) { cancel(); t.Error("second instance started") }); err == nil {
				t.Error("missing lock error")
			}
			check(t, c.Stop(ctx))
			check(t, <-done)
		}
		cancel()
		for _, name := range []string{"token", "address"} {
			if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
				t.Errorf("stale %s", name)
			}
		}
	}
}

func TestProgressStream(t *testing.T) {
	var percent int
	var speed string
	p := progressWriter{report: func(n int, v string) { percent = n; speed = v }}
	for _, s := range []string{"secret code\rfile 2", "7% |██   | (197/704 kB, 1.", "8 MB/s) [0s:0s]"} {
		p.Write([]byte(s))
	}
	if percent != 27 || speed != "1.8 MB/s" {
		t.Fatalf("progress %d %q", percent, speed)
	}
	p.Write([]byte("\rfile 100% |████| (704/704 kB, 700 kB/s)"))
	if percent != 100 || speed != "700 kB/s" {
		t.Fatal("did not finish")
	}
}

func TestTopInputAndScreen(t *testing.T) {
	keys := make(chan byte, 10)
	readKeys(t.Context(), strings.NewReader("\x1b[B\x1b[Appxq"), keys)
	var got []byte
	for k := range keys {
		got = append(got, k)
	}
	if string(got) != "jkppxq" {
		t.Fatalf("keys %q", got)
	}
	jobs := []Job{{ID: "FIRST", State: Paused}, {ID: "SECOND", State: Running, Transfer: Transfer{Files: []string{"a\x1b[2J.bin"}}, Percent: 43, Speed: "1.2 MB/s"}}
	display := screen(jobs, 1, 90, 7, "")
	for _, part := range []string{"> SECOND", "43%", "1.2 MB/s", "p pause/resume"} {
		if !strings.Contains(display, part) {
			t.Fatalf("missing %q in %q", part, display)
		}
	}
	if strings.Contains(display, "FIRST") || strings.Contains(display, "\x1b[2J") {
		t.Fatal("off-screen row or terminal escape rendered")
	}
	if clip("a中文", 4) != "a中…" {
		t.Fatal("wrong display width")
	}
}
