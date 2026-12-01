// Package eventjournal keeps the human-readable event log (logs/Events-<date>.txt,
// one "HH:MM:SS <character> — <message>" line per notable event) and each
// character's last problem, shown on the dashboard's warning bar.
package eventjournal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"d2rm.local/lilith/internal/event"
)

// Problem is the most recent issue a character ran into.
type Problem struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

type Journal struct {
	dir  string
	mu   sync.Mutex
	last map[string]Problem
}

var (
	defaultMu sync.Mutex
	def       *Journal
)

// New creates a journal writing into dir.
func New(dir string) *Journal {
	return &Journal{dir: dir, last: map[string]Problem{}}
}

// SetDefault installs the process-wide journal.
func SetDefault(j *Journal) {
	defaultMu.Lock()
	def = j
	defaultMu.Unlock()
}

// Default returns the process-wide journal (nil-safe methods).
func Default() *Journal {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	return def
}

// LastProblem returns the character's last problem, if any.
func (j *Journal) LastProblem(supervisor string) *Problem {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	p, ok := j.last[supervisor]
	if !ok {
		return nil
	}
	return &p
}

// Record writes one journal line; problems also become the last problem.
func (j *Journal) Record(supervisor, text string, problem bool) {
	if j == nil {
		return
	}
	now := time.Now()
	j.mu.Lock()
	defer j.mu.Unlock()
	if problem {
		j.last[supervisor] = Problem{At: now, Text: text}
	}
	if err := os.MkdirAll(j.dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(j.dir, "Events-"+now.Format("2006-01-02")+".txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s — %s\n", now.Format("15:04:05"), supervisor, text)
}

// Handle subscribes the journal to the event bus.
func (j *Journal) Handle(_ context.Context, e event.Event) error {
	switch ev := e.(type) {
	case event.RunFinishedEvent:
		switch ev.Reason {
		case event.FinishedChicken:
			j.Record(e.Supervisor(), "character chicken", true)
		case event.FinishedMercChicken:
			j.Record(e.Supervisor(), "mercenary chicken", true)
		case event.FinishedDied:
			j.Record(e.Supervisor(), "character died", true)
		case event.FinishedError:
			j.Record(e.Supervisor(), "the run finished with an error", true)
		}
	case event.GameFinishedEvent:
		if ev.Reason == event.FinishedError && e.Message() != "" {
			j.Record(e.Supervisor(), e.Message(), true)
		}
	case event.ItemBlackListedEvent:
		j.Record(e.Supervisor(), "item could not be picked up: "+string(ev.Item.Item.Name), false)
	}
	return nil
}
