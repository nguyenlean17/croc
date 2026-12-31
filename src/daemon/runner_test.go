package daemon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/tcp"
)

// Reserve both ports before starting the croc relay to avoid a free-port race.
func localRelay(t *testing.T) CrocRunner {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	listen := func(banner ...string) net.Listener {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		check(t, err)
		wg.Go(func() {
			err := tcp.RunWithListener(ln, "pass123", tcp.WithCtx(ctx), tcp.WithLogLevel("warn"), tcp.WithBanner(banner...))
			if ctx.Err() == nil {
				t.Errorf("relay exited unexpectedly: %v", err)
			}
		})
		return ln
	}
	data := listen()
	_, port, err := net.SplitHostPort(data.Addr().String())
	check(t, err)
	control := listen(port)
	return CrocRunner{RelayAddress: control.Addr().String()}
}

func TestAPILocalRelay(t *testing.T) {
	relay := localRelay(t)
	store := tempStore(t)
	s, err := NewScheduler(store, relay, 2)
	check(t, err)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	api := startAPI(t, s)
	src, dst := t.TempDir(), t.TempDir()
	name := "transfer.bin"
	payload := bytes.Repeat([]byte("croc local relay test\x00"), 32000)
	digest := sha256.Sum256(payload)
	source := filepath.Join(src, name)
	check(t, os.WriteFile(source, payload, 0600))
	check(t, os.WriteFile(filepath.Join(dst, "unrelated.txt"), []byte("other"), 0600))
	sent := api.submit(t, Transfer{Direction: "send", Files: []string{source}})
	api.submit(t, Transfer{Direction: "recv", Code: sent.Code, OutDir: dst})
	deadline := time.Now().Add(45 * time.Second)
	var history []Job
	for {
		api.request(t, "GET", "/history", nil, 200, &history)
		for _, j := range history {
			if j.State != Completed {
				t.Fatalf("%s ended %s: %s", j.Direction, j.State, j.Error)
			}
		}
		if len(history) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("local relay transfer timed out")
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, err := os.ReadFile(filepath.Join(dst, name))
	check(t, err)
	if !bytes.Equal(got, payload) {
		t.Fatal("received contents differ")
	}
	check(t, s.Close())
	saved, err := store.load()
	check(t, err)
	if len(saved) != 2 {
		t.Fatal("incomplete persisted history")
	}
	for _, j := range append(history, saved...) {
		if j.Code != "" || j.Duration <= 0 || j.StartedAt.IsZero() || j.State != Completed || len(j.Records) != 1 {
			t.Fatalf("incomplete %s history", j.Direction)
		}
		f := j.Records[0]
		if filepath.Base(f.Path) != name || f.Size != int64(len(payload)) || f.SHA256 != hex.EncodeToString(digest[:]) {
			t.Fatalf("wrong %s record: %+v", j.Direction, f)
		}
	}
}
