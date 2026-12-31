package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"time"

	"github.com/schollz/croc/v11/src/logger"
)

type processRunner struct {
	executable string
	config     CrocRunner
}
type workRequest struct {
	Config CrocRunner
	Job    Job
}
type workResult struct {
	Records []FileRecord
	Error   string
}

// A private stdin pipe carries secrets and signals cancellation by EOF.
// Each worker has its own stderr so simultaneous croc progress bars never mix.
func (r processRunner) Run(ctx context.Context, job *Job) error {
	// A waiting relay probes for disconnects once per second. A quick
	// resume may briefly pair with its own previous connection.
	err := r.attempt(ctx, job)
	if err != nil && err.Error() == "EOF" && job.Direction == "send" && job.Duration > 0 && job.Percent == 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
			return r.attempt(ctx, job)
		}
	}
	return err
}

func (r processRunner) attempt(ctx context.Context, job *Job) error {
	request := workRequest{r.config, *job}
	cmd := exec.CommandContext(ctx, r.executable, "--worker")
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer input.Close()
	cmd.Cancel = func() error { return input.Close() }
	cmd.WaitDelay = 4 * time.Second
	var result bytes.Buffer
	cmd.Stdout = &result
	cmd.Stderr = &progressWriter{report: func(percent int, speed string) {
		job.Percent = percent
		if job.report != nil {
			job.report(percent, speed)
		}
	}}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := json.NewEncoder(input).Encode(request); err != nil {
		input.Close()
		cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		return err
	}
	var out workResult
	if err := json.Unmarshal(result.Bytes(), &out); err != nil {
		return err
	}
	if out.Error != "" {
		return errors.New(out.Error)
	}
	job.Records = out.Records
	return nil
}

func RunWorker() error {
	var req workRequest
	dec := json.NewDecoder(os.Stdin)
	if err := dec.Decode(&req); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { io.Copy(io.Discard, os.Stdin); cancel() }()
	// Reserve stdout for the result, including when croc prints terminal messages.
	output := os.Stdout
	os.Stdout = os.Stderr
	logger.SetOutput(io.Discard)
	err := req.Config.Run(ctx, &req.Job)
	result := workResult{Records: req.Job.Records}
	if err != nil {
		result.Error = err.Error()
	}
	return json.NewEncoder(output).Encode(result)
}

// croc's public client renders progress on stderr. Only accept a percentage
// followed by its bar and byte counters. Never forward arbitrary terminal text.
var barPattern = regexp.MustCompile(`(?:^|\s)([0-9]{1,3})%\s*\|[^|]*\|\s*\([^)]*\)`)
var ratePattern = regexp.MustCompile(`([0-9.]+\s*[kKMGTPE]?i?B/s)`)

type progressWriter struct {
	pending []byte
	report  func(int, string)
}

func (p *progressWriter) Write(data []byte) (int, error) {
	n := len(data)
	if p.report == nil {
		return n, nil
	}
	p.pending = append(p.pending, data...)
	for {
		bar := barPattern.FindSubmatchIndex(p.pending)
		if bar == nil {
			break
		}
		percent, _ := strconv.Atoi(string(p.pending[bar[2]:bar[3]]))
		speed := ratePattern.FindString(string(p.pending[bar[0]:bar[1]]))
		if percent <= 100 {
			p.report(percent, speed)
		}
		p.pending = p.pending[bar[1]:]
	}
	if len(p.pending) > 4096 {
		p.pending = p.pending[len(p.pending)-4096:]
	}
	return n, nil
}
