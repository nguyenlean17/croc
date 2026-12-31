package daemon

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

func configDir() (string, error) {
	if dir := os.Getenv("CROC_DAEMON_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "croc", "daemon"), nil
}

// Serve holds the lock from before recovery until every transfer has stopped.
func Serve(ctx context.Context, addr string, limit int, relay string, ready func(string)) error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	store, err := NewStore(dir)
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = lockStore(lock); err != nil {
		return fmt.Errorf("cannot lock daemon directory (already running?): %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	runner := processRunner{exe, CrocRunner{RelayAddress: relay, RelayPassword: os.Getenv("CROC_PASS")}}
	s, err := newScheduler(store, runner, limit)
	if err != nil {
		return err
	}
	server, ln, err := ListenAPI(addr, s, stop)
	if err != nil {
		return err
	}
	defer ln.Close()
	defer removeEndpoint(filepath.Join(dir, "token"))
	address := filepath.Join(dir, "address")
	if err := os.WriteFile(address, []byte(ln.Addr().String()), 0600); err != nil {
		return err
	}
	defer removeEndpoint(address)
	s.mu.Lock()
	s.dispatch()
	s.mu.Unlock()
	if err := s.Err(); err != nil {
		return errors.Join(err, s.Close())
	}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(ln) }()
	ready(ln.Addr().String())
	select {
	case err = <-finished:
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = server.Shutdown(timeout)
		if err != nil {
			server.Close()
		}
		<-finished
	}
	return errors.Join(err, s.Close())
}

// Start launches the sibling crocd executable. Only the initial readiness
// message uses the pipe. The service owns no terminal handles afterwards.
func Start(ctx context.Context, addr string, limit int, relay string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	name := "crocd"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(exe), name)
	if _, err := os.Stat(path); err != nil {
		path, err = exec.LookPath(name)
		if err != nil {
			return "", errors.New("install crocd next to croc or on PATH")
		}
	}
	cmd := exec.Command(path, "--listen", addr, "--max-concurrent", strconv.Itoa(limit), "--relay", relay, "--background")
	detach(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	defer pipe.Close()
	if err := cmd.Start(); err != nil {
		return "", err
	}
	response := make(chan string, 1)
	go func() { scanner := bufio.NewScanner(pipe); scanner.Scan(); response <- scanner.Text() }()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	select {
	case line := <-response:
		if !validAddress(line) {
			cmd.Wait()
			if line == "" {
				line = "crocd exited before startup"
			}
			return "", errors.New(line)
		}
		return line, cmd.Process.Release()
	case <-ctx.Done():
		cmd.Process.Kill()
		cmd.Wait()
		return "", ctx.Err()
	}
}

// Allow short-lived readers to release their handles before removing a file.
func removeEndpoint(path string) {
	for i := 0; i < 10; i++ {
		if err := os.Remove(path); err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}
