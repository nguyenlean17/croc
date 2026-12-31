package daemon

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

const DefaultMaxConcurrent = 2

// Runner receives an isolated job copy. It fills Records on success and must return only after the transfer stops.
type Runner interface {
	Run(context.Context, *Job) error
}

type Scheduler struct {
	mu      sync.Mutex
	store   *Store
	runner  Runner
	limit   int
	jobs    []Job
	active  map[string]context.CancelFunc
	wg      sync.WaitGroup
	closed  bool
	saveErr error
}

// NewScheduler recovers interrupted transfers and starts dispatching immediately.
func NewScheduler(store *Store, runner Runner, limit int) (*Scheduler, error) {
	s, err := newScheduler(store, runner, limit)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.dispatch()
	s.mu.Unlock()
	return s, nil
}

func newScheduler(store *Store, runner Runner, limit int) (*Scheduler, error) {
	if store == nil || runner == nil || limit < 1 {
		return nil, errors.New("scheduler requires store, runner and positive concurrency")
	}
	jobs, err := store.load()
	if err != nil {
		return nil, err
	}
	changed := false
	for i := range jobs {
		if jobs[i].State == Running {
			jobs[i].State = Queued
			jobs[i].UpdatedAt = time.Now().UTC()
			changed = true
		}
	}
	if changed {
		if err := store.save(jobs); err != nil {
			return nil, err
		}
	}
	s := &Scheduler{
		store: store, runner: runner, limit: limit, jobs: jobs,
		active: make(map[string]context.CancelFunc),
	}
	return s, nil
}

func (j Job) clone() Job {
	j.Files = slices.Clone(j.Files)
	j.Records = slices.Clone(j.Records)
	return j
}

func (s *Scheduler) List() []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Job, len(s.jobs))
	for i, j := range s.jobs {
		out[i] = j.clone()
	}
	return out
}

// Err reports asynchronous storage failures. Dispatch stops on such a failure.
func (s *Scheduler) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveErr
}

func (s *Scheduler) available() error {
	if s.saveErr != nil {
		return s.saveErr
	}
	if s.closed {
		return errors.New("scheduler closed")
	}
	return nil
}

func (s *Scheduler) Enqueue(t Transfer) (Job, error) {
	if t.Priority == "" {
		t.Priority = Normal
	}
	if err := t.validate(true); err != nil {
		return Job{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.available(); err != nil {
		return Job{}, err
	}
	now := time.Now().UTC()
	j := Job{Transfer: t, ID: rand.Text(), State: Queued, CreatedAt: now, UpdatedAt: now}
	jobs := append(s.jobs, j.clone())
	if err := s.store.save(jobs); err != nil {
		return Job{}, err
	}
	s.jobs = jobs
	s.dispatch()
	return j, nil
}

func (s *Scheduler) Pause(id string) error  { return s.change(id, Paused) }
func (s *Scheduler) Resume(id string) error { return s.change(id, Queued) }
func (s *Scheduler) Cancel(id string) error { return s.change(id, Canceled) }

func (s *Scheduler) change(id string, to State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.available(); err != nil {
		return err
	}
	for i, j := range s.jobs {
		if j.ID != id {
			continue
		}
		switch j.State {
		case Queued, Running:
			if to != Paused && to != Canceled {
				return fmt.Errorf("cannot resume %s job", j.State)
			}
		case Paused:
			if to != Queued && to != Canceled {
				return errors.New("job already paused")
			}
		default:
			return fmt.Errorf("job already %s", j.State)
		}
		if err := s.update(i, to, ""); err != nil {
			s.jobs[i] = j
			return err
		}
		if cancel := s.active[id]; cancel != nil && to != Queued {
			cancel()
		}
		s.dispatch()
		return nil
	}
	return fmt.Errorf("unknown job %q", id)
}

func (s *Scheduler) update(i int, state State, message string) error {
	j := &s.jobs[i]
	now := time.Now().UTC()
	if j.State == Running && now.After(j.UpdatedAt) {
		j.Duration += now.Sub(j.UpdatedAt)
	}
	if state == Running && j.StartedAt.IsZero() {
		j.StartedAt = now
	}
	j.State, j.Error, j.UpdatedAt = state, message, now
	j.Speed = ""
	if state == Completed {
		j.Percent = 100
	}
	if state == Running {
		j.Percent = 0
	}
	if state == Completed || state == Failed || state == Canceled {
		j.Code = ""
	}
	return s.store.save(s.jobs)
}

// dispatch holds mu. Jobs stay in insertion order, breaking priority ties FIFO.
// A canceled context still occupies a slot until its runner actually exits.
func (s *Scheduler) dispatch() {
	for s.available() == nil && len(s.active) < s.limit {
		next := -1
		for i, j := range s.jobs {
			if j.State != Queued || s.active[j.ID] != nil {
				continue
			}
			if next == -1 || rank[j.Priority] > rank[s.jobs[next].Priority] {
				next = i
			}
		}
		if next == -1 {
			return
		}
		before := s.jobs[next]
		if err := s.update(next, Running, ""); err != nil {
			s.jobs[next] = before
			s.saveErr = err
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.active[before.ID] = cancel
		s.wg.Add(1)
		go s.run(ctx, next, s.jobs[next].clone())
	}
}

func (s *Scheduler) run(ctx context.Context, i int, job Job) {
	defer s.wg.Done()
	err := ctx.Err()
	if err == nil {
		attempt := job
		attempt.report = func(percent int, speed string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if ctx.Err() == nil && s.jobs[i].State == Running {
				s.jobs[i].Percent = percent
				s.jobs[i].Speed = speed
			}
		}
		err = s.runner.Run(ctx, &attempt)
		job.Records = slices.Clone(attempt.Records)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active[job.ID]()
	delete(s.active, job.ID)
	// Pause, resume or cancel may already have committed the next state.
	if s.jobs[i].State == Running {
		state, message := Completed, ""
		if s.closed && err != nil {
			state = Queued
		} else if err != nil {
			state, message = Failed, err.Error()
		}
		if state == Completed {
			s.jobs[i].Records = job.Records
		}
		if e := s.update(i, state, message); e != nil {
			s.saveErr = e
		}
	}
	s.dispatch()
}

// Close interrupts active transfers and waits for their final state to be saved.
func (s *Scheduler) Close() error {
	s.mu.Lock()
	s.closed = true
	for _, cancel := range s.active {
		cancel()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return s.Err()
}
