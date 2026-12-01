package droplog

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"d2rm.local/lilith/internal/config"
	"d2rm.local/lilith/internal/event"
	"d2rm.local/lilith/internal/itemlog"
	"github.com/hectorgimenez/d2go/pkg/data"
)

// Record is one droplog line: an item lifecycle step. Lines
// written before outcomes existed have an empty Outcome and mean "stashed".
type Record struct {
	Time       time.Time `json:"time"`
	Supervisor string    `json:"supervisor"`
	Character  string    `json:"character"` // in-game character name
	Profile    string    `json:"profile"`   // config folder name
	GameID     string    `json:"game_id,omitempty"`
	Outcome    string    `json:"outcome,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Drop       data.Drop `json:"drop"`
}

type Writer struct {
	logDir string
	logger *slog.Logger
	mu     sync.Mutex
}

func NewWriter(logDir string, logger *slog.Logger) *Writer {
	return &Writer{logDir: logDir, logger: logger}
}

// Handle persists item lifecycle events to the daily JSONL file; missed items
// go to a separate droplog-missed-<id>.jsonl so they don't crowd the daily log.
func (w *Writer) Handle(_ context.Context, e event.Event) error {
	var rec Record
	switch ev := e.(type) {
	case event.ItemStashedEvent:
		rec = Record{Outcome: event.ItemStashedOut, Drop: ev.Item, GameID: itemlog.GameID()}
	case event.ItemOutcomeEvent:
		if ev.Outcome == event.ItemStashedOut {
			return nil // recorded with its rule via ItemStashedEvent
		}
		rec = Record{Outcome: ev.Outcome, Reason: ev.Reason, Drop: ev.Item, GameID: ev.GameID}
	default:
		return nil
	}

	sup := e.Supervisor()
	rec.Time = e.OccurredAt()
	rec.Supervisor = sup
	if cfg, found := config.GetCharacter(sup); found && cfg != nil {
		rec.Character = cfg.CharacterName
		rec.Profile = cfg.ConfigFolderName
	}

	if err := os.MkdirAll(w.logDir, 0o755); err != nil {
		w.logger.Error("Failed to create droplog directory", slog.Any("error", err), slog.String("dir", w.logDir))
		return nil // don't break the bot because of logging errors
	}

	file := filepath.Join(w.logDir, fmt.Sprintf("droplog-%s.jsonl", time.Now().Format("2006-01-02")))
	if rec.Outcome == event.ItemMissed {
		file = filepath.Join(w.logDir, "droplog-missed-"+w.missedID()+".jsonl")
	}

	enc, err := json.Marshal(rec)
	if err != nil {
		w.logger.Error("Failed to encode droplog record", slog.Any("error", err))
		return nil
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		w.logger.Error("Failed to open droplog file", slog.Any("error", err), slog.String("file", file))
		return nil
	}
	defer f.Close()
	if _, err = f.Write(append(enc, '\n')); err != nil {
		w.logger.Error("Failed to write droplog record", slog.Any("error", err))
	}
	return nil
}

func (w *Writer) missedID() string {
	abs, err := filepath.Abs(w.logDir)
	if err != nil {
		abs = w.logDir
	}
	sum := md5.Sum([]byte(strings.ToLower(abs)))
	return hex.EncodeToString(sum[:])
}

// ReadAll scans the log directory for droplog-*.jsonl files, parses them, and returns all records.
func ReadAll(logDir string) ([]Record, error) {
	files, err := filepath.Glob(filepath.Join(logDir, "droplog-*.jsonl"))
	if err != nil {
		return nil, err
	}

	// Sort by name (date) ascending
	sortStrings(files)

	var out []Record
	for _, fpath := range files {
		f, err := os.Open(fpath)
		if err != nil {
			continue
		}
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadString('\n')
			if len(line) > 0 {
				var rec Record
				if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &rec); err == nil {
					out = append(out, rec)
				}
			}
			if err != nil {
				if err == io.EOF {
					break
				}
				break
			}
		}
		f.Close()
	}
	return out, nil
}

// minimal local sort to avoid pulling extra deps
func sortStrings(a []string) {
	for i := 0; i < len(a); i++ {
		for j := i + 1; j < len(a); j++ {
			if a[j] < a[i] {
				a[i], a[j] = a[j], a[i]
			}
		}
	}
}
