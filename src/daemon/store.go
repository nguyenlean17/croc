// Package daemon manages persistent background transfers.
package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type State string

const (
	Queued    State = "queued"
	Running   State = "running"
	Paused    State = "paused"
	Completed State = "completed"
	Failed    State = "failed"
	Canceled  State = "canceled"
)

type Priority string

const (
	Low    Priority = "low"
	Normal Priority = "normal"
	High   Priority = "high"
)

var rank = map[Priority]int{Low: 1, Normal: 2, High: 3}

type Transfer struct {
	Direction string   `json:"direction"`
	Files     []string `json:"files,omitempty"`
	Overwrite bool     `json:"overwrite,omitempty"`
	OutDir    string   `json:"out_dir,omitempty"`
	Code      string   `json:"code,omitempty"`
	Priority  Priority `json:"priority"`
}

func (t Transfer) validate(requireCode bool) error {
	if rank[t.Priority] == 0 {
		return fmt.Errorf("invalid priority %q", t.Priority)
	}
	switch t.Direction {
	case "send":
		if len(t.Files) == 0 {
			return errors.New("send requires files")
		}
	case "recv":
		if requireCode && t.Code == "" {
			return errors.New("recv requires a code")
		}
	default:
		return fmt.Errorf("invalid direction %q", t.Direction)
	}
	return nil
}

type FileRecord struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Job struct {
	Percent   int    `json:"percent,omitempty"`
	Speed     string `json:"speed,omitempty"`
	report    func(int, string)
	StartedAt time.Time     `json:"started_at,omitzero"`
	Duration  time.Duration `json:"duration_ns"`
	Records   []FileRecord  `json:"records,omitempty"`
	Transfer
	ID        string    `json:"id"`
	State     State     `json:"state"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Error     string    `json:"error,omitempty"`
}

// Store is owned by one scheduler. An empty directory selects the user config.
type Store struct {
	path string
}

func NewStore(dir string) (*Store, error) {
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "croc", "daemon")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Store{path: filepath.Join(dir, "jobs.json")}, nil
}

func (s *Store) load() ([]Job, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []Job{}, nil
	}
	if err != nil {
		return nil, err
	}
	var jobs []Job
	if err := json.Unmarshal(data, &jobs); err != nil {
		return nil, fmt.Errorf("decode jobs.json: %w", err)
	}
	if jobs == nil {
		return nil, errors.New("jobs.json must contain an array")
	}
	seen := make(map[string]bool)
	for _, j := range jobs {
		if j.ID == "" || seen[j.ID] {
			return nil, errors.New("missing or duplicate job ID")
		}
		seen[j.ID] = true
		if err := j.validate(j.State == Queued || j.State == Running || j.State == Paused); err != nil {
			return nil, fmt.Errorf("job %s: %w", j.ID, err)
		}
		switch j.State {
		case Queued, Running, Paused, Completed, Failed, Canceled:
		default:
			return nil, fmt.Errorf("job %s: invalid state %q", j.ID, j.State)
		}
	}
	return jobs, nil
}

func (s *Store) save(jobs []Job) error {
	f, err := privateTemp(filepath.Dir(s.path), ".jobs-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(jobs)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}
