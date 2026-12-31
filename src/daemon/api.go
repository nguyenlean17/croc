package daemon

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/schollz/croc/v11/src/codephrase"
)

const DefaultListen = "127.0.0.1:9099"

// ListenAPI binds before publishing a fresh token. The caller owns Serve and
// Shutdown. stop should signal the daemon's shutdown loop without blocking.
func ListenAPI(addr string, s *Scheduler, stop func()) (*http.Server, net.Listener, error) {
	if addr == "" {
		addr = DefaultListen
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		return nil, nil, errors.New("daemon must listen on 127.0.0.1")
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return nil, nil, err
	}
	token := rand.Text()
	if err := writeToken(filepath.Dir(s.store.path), token); err != nil {
		ln.Close()
		return nil, nil, err
	}
	server := &http.Server{
		Handler:           apiHandler(s, token, stop),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
		MaxHeaderBytes: 16 << 10,
	}
	return server, ln, nil
}

func writeToken(dir, token string) error {
	f, err := privateTemp(dir, ".token-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(token)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "token"))
}

func reply(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

func apiHandler(s *Scheduler, token string, stop func()) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /jobs", func(w http.ResponseWriter, r *http.Request) {
		var t Transfer
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		d.DisallowUnknownFields()
		if d.Decode(&t) != nil || d.Decode(new(any)) != io.EOF {
			problem(w, 400, "invalid transfer JSON")
			return
		}
		if t.Priority == "" {
			t.Priority = Normal
		}
		if err := t.validate(true); err != nil {
			problem(w, 400, err.Error())
			return
		}
		if t.Code == "" {
			code, err := codephrase.Generate()
			if err != nil {
				problem(w, 500, "cannot generate code")
				return
			}
			t.Code = code
		}
		if _, err := codephrase.Parse(t.Code); err != nil {
			problem(w, 400, "invalid transfer code")
			return
		}
		job, err := s.Enqueue(t)
		if err != nil {
			problem(w, 503, "unable to queue transfer")
			return
		}
		// Only the enqueue response returns the code needed by the peer.
		reply(w, 201, job)
	})
	list := func(w http.ResponseWriter, r *http.Request) {
		jobs := s.List()
		result := jobs[:0]
		for _, j := range jobs {
			terminal := j.State == Completed || j.State == Failed || j.State == Canceled
			if r.URL.Path == "/history" && !terminal {
				continue
			}
			j.Code = ""
			result = append(result, j)
		}
		reply(w, 200, result)
	}
	mux.HandleFunc("GET /jobs", list)
	mux.HandleFunc("GET /history", list)
	for action, change := range map[string]func(string) error{
		"pause": s.Pause, "resume": s.Resume, "cancel": s.Cancel,
	} {
		mux.HandleFunc("POST /jobs/{id}/"+action, func(w http.ResponseWriter, r *http.Request) {
			if err := change(r.PathValue("id")); err != nil {
				problem(w, 409, err.Error())
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		if s.Err() != nil {
			problem(w, 503, "job storage failure")
			return
		}
		counts := make(map[State]int)
		for _, j := range s.List() {
			counts[j.State]++
		}
		reply(w, 200, map[string]any{"max_concurrent": s.limit, "counts": counts})
	})
	mux.HandleFunc("POST /stop", func(w http.ResponseWriter, r *http.Request) {
		if stop == nil {
			problem(w, 503, "shutdown unavailable")
			return
		}
		w.WriteHeader(http.StatusAccepted)
		stop()
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		auth := r.Header.Get("Authorization")
		if token == "" || subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			problem(w, 401, "unauthorized")
			return
		}
		if strings.Contains(r.URL.Path, "//") {
			problem(w, 400, "invalid path")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
