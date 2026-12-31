package daemon

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type attempt struct {
	id   string
	ctx  context.Context
	done chan error
}

type testRunner chan attempt

func (r testRunner) Run(ctx context.Context, job *Job) error {
	a := attempt{job.ID, ctx, make(chan error, 1)}
	select {
	case r <- a:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-a.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r testRunner) next(t *testing.T) attempt {
	t.Helper()
	select {
	case a := <-r:
		return a
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for runner")
		return attempt{}
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func openQueue(t *testing.T, store *Store, limit int) (*Scheduler, testRunner) {
	t.Helper()
	r := make(testRunner, 32)
	s, err := NewScheduler(store, r, limit)
	check(t, err)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s, r
}

func enqueue(t *testing.T, s *Scheduler, priority Priority) string {
	t.Helper()
	j, err := s.Enqueue(Transfer{Direction: "send", Files: []string{"file"}, Priority: priority})
	check(t, err)
	return j.ID
}

func awaitState(t *testing.T, s *Scheduler, id string, want State) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, j := range s.List() {
			if j.ID == id && j.State == want {
				return
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("job %s did not reach %s: %+v", id, want, s.List())
}

func TestPriorityFIFO(t *testing.T) {
	s, r := openQueue(t, tempStore(t), 1)
	enqueue(t, s, Normal)
	first := r.next(t)
	low := enqueue(t, s, Low)
	normal := enqueue(t, s, "")
	high1 := enqueue(t, s, High)
	high2 := enqueue(t, s, High)
	first.done <- nil
	for _, id := range []string{high1, high2, normal, low} {
		a := r.next(t)
		if a.id != id {
			t.Fatalf("started %s, expected %s", a.id, id)
		}
		a.done <- nil
	}
	awaitState(t, s, low, Completed)
}

func TestConcurrentEnqueue(t *testing.T) {
	s, r := openQueue(t, tempStore(t), DefaultMaxConcurrent)
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Enqueue(Transfer{Direction: "recv", Code: "test-code"})
			if err != nil {
				t.Error(err)
			}
			s.List()
		}()
	}
	wg.Wait()
	a, b := r.next(t), r.next(t)
	jobs := s.List()
	if len(jobs) != 10 || a.id == b.id {
		t.Fatal("missing jobs or duplicate attempt")
	}
	for _, j := range jobs {
		if (j.State == Running) != (j.ID == a.id || j.ID == b.id) {
			t.Fatalf("unexpected active set: %+v", jobs)
		}
	}
	a.done <- errors.New("offline")
	c := r.next(t)
	awaitState(t, s, a.id, Failed)
	if c.id == a.id || c.id == b.id {
		t.Fatal("started a duplicate")
	}
}

func TestPauseResumeCancel(t *testing.T) {
	s, r := openQueue(t, tempStore(t), 1)
	id := enqueue(t, s, Normal)
	first := r.next(t)
	other := enqueue(t, s, High)
	check(t, s.Pause(other))
	check(t, s.Pause(id))
	if first.ctx.Err() == nil {
		t.Fatal("pause did not cancel context")
	}
	check(t, s.Resume(id))
	second := r.next(t)
	if second.id != id || second.ctx.Err() != nil {
		t.Fatal("resume did not start fresh attempt")
	}
	check(t, s.Cancel(id))
	check(t, s.Cancel(other))
	check(t, s.Close())
	for _, j := range s.List() {
		if j.State != Canceled {
			t.Fatal("runner overwrote canceled state")
		}
	}
}

func TestSnapshotIsolationAndInvalidTransitions(t *testing.T) {
	s, r := openQueue(t, tempStore(t), 1)
	id := enqueue(t, s, Normal)
	a := r.next(t)
	s.List()[0].Files[0] = "changed"
	if s.List()[0].Files[0] != "file" || s.Resume(id) == nil || s.Cancel("missing") == nil {
		t.Fatal("invalid update accepted")
	}
	a.done <- nil
	awaitState(t, s, id, Completed)
	if s.Pause(id) == nil || s.Cancel(id) == nil {
		t.Fatal("terminal state changed")
	}
}

type slowStopRunner struct {
	started testRunner
	release chan struct{}
}

func (r slowStopRunner) Run(ctx context.Context, job *Job) error {
	r.started <- attempt{id: job.ID, ctx: ctx}
	<-ctx.Done()
	<-r.release
	return ctx.Err()
}

func TestResumeWaitsForPreviousAttempt(t *testing.T) {
	r := slowStopRunner{make(testRunner, 4), make(chan struct{})}
	s, err := NewScheduler(tempStore(t), r, 2)
	check(t, err)
	release := sync.OnceFunc(func() { close(r.release) })
	defer func() {
		release()
		check(t, s.Close())
	}()
	id := enqueue(t, s, Normal)
	first := r.started.next(t)
	check(t, s.Pause(id))
	check(t, s.Resume(id))
	if first.ctx.Err() == nil || s.List()[0].State != Queued {
		t.Fatal("resumed before previous attempt exited")
	}
	other := enqueue(t, s, Low)
	if r.started.next(t).id != other {
		t.Fatal("free slot should run a different job")
	}
	release()
	if r.started.next(t).id != id {
		t.Fatal("expected resumed job after cleanup")
	}
}
