package daemon

import (
	"os"
	"path/filepath"
	"testing"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	store, err := NewStore(t.TempDir())
	check(t, err)
	return store
}

func TestRecoverAfterCrash(t *testing.T) {
	store := tempStore(t)
	send := Transfer{Direction: "send", Priority: Normal, Files: []string{"file"}}
	check(t, store.save([]Job{
		{ID: "interrupted", State: Running, Transfer: send},
		{ID: "paused", State: Paused, Transfer: send},
		{ID: "waiting", State: Queued, Transfer: send},
		{ID: "history", State: Completed, Transfer: Transfer{Direction: "recv", Priority: Normal}},
	}))
	s, r := openQueue(t, store, 1)
	if r.next(t).id != "interrupted" {
		t.Fatal("interrupted job lost its place")
	}
	check(t, s.Close())
	jobs, err := store.load()
	check(t, err)
	if len(jobs) != 4 || jobs[0].State != Queued || jobs[1].State != Paused ||
		jobs[2].State != Queued || jobs[3].State != Completed {
		t.Fatalf("bad shutdown snapshot: %+v", jobs)
	}
	restarted, next := openQueue(t, store, 1)
	a := next.next(t)
	if a.id != "interrupted" {
		t.Fatal("wrong job after restart")
	}
	a.done <- nil
	if next.next(t).id != "waiting" {
		t.Fatal("paused or completed job dispatched")
	}
	awaitState(t, restarted, "interrupted", Completed)
}

func TestCorruptStoreIsPreserved(t *testing.T) {
	store := tempStore(t)
	for _, input := range []string{"[", "null", "[{}]"} {
		check(t, os.WriteFile(store.path, []byte(input), 0600))
		if _, err := NewScheduler(store, make(testRunner), 1); err == nil {
			t.Fatalf("accepted invalid snapshot %q", input)
		}
		data, err := os.ReadFile(store.path)
		check(t, err)
		if string(data) != input {
			t.Fatal("overwrote invalid snapshot")
		}
	}
}

func TestSaveFailureRollsBackPause(t *testing.T) {
	store := tempStore(t)
	s, r := openQueue(t, store, 1)
	id := enqueue(t, s, Normal)
	a := r.next(t)
	// A directory cannot be replaced by a file, even when testing as root.
	backup := store.path + ".backup"
	check(t, os.Rename(store.path, backup))
	check(t, os.Mkdir(store.path, 0700))
	err := s.Pause(id)
	check(t, os.Remove(store.path))
	check(t, os.Rename(backup, store.path))
	if err == nil || a.ctx.Err() != nil || s.List()[0].State != Running {
		t.Fatal("failed write must leave the transfer running")
	}
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(store.path), ".jobs-*.tmp"))
	check(t, err)
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}
