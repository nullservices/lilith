// Package clientexit appends one line per game-client exit to
// logs/client-exits.jsonl: who closed the client, why, and
// whether it crashed on its own.
package clientexit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Record is one client exit.
type Record struct {
	Time            time.Time `json:"time"`
	Character       string    `json:"character"`
	PID             int       `json:"pid"`
	LifetimeSeconds float64   `json:"lifetime_seconds"`
	Reason          string    `json:"reason"` // bot_restart / user_stop / crash / ...
	Rule            string    `json:"rule"`
	RemoteAddr      string    `json:"remote_addr"`
	Handler         string    `json:"handler"`
	XLocal          string    `json:"x_local"`
	Method          string    `json:"method"` // kill / crash
	ExitCode        *int      `json:"exit_code"`
	InGame          bool      `json:"in_game"`
	GameTimeSeconds *float64  `json:"game_time_seconds"`
}

var (
	mu  sync.Mutex
	dir = "logs"
)

// SetDir sets the log folder.
func SetDir(d string) {
	mu.Lock()
	dir = d
	mu.Unlock()
}

// Write appends a record.
func Write(r Record) {
	if r.Time.IsZero() {
		r.Time = time.Now()
	}
	b, err := json.Marshal(r)
	if err != nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "client-exits.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

// Since returns the lifetime of a process started at start (0 if unknown).
func Since(start time.Time) float64 {
	if start.IsZero() {
		return 0
	}
	return time.Since(start).Seconds()
}
