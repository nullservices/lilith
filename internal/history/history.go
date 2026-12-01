// Package history persists run and session records in history/runs.sqlite and
// serves the panel's run history (Runs & Statistics). The schema and the JSON
// record shape are stable, so the same database is readable by
// either tool.
package history

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

const (
	KindRun     = "run"
	KindSession = "session"

	ResultOK      = "ok"
	ResultStopped = "stopped"
	ResultStuck   = "stuck"
)

// Snapshot is the character state captured at the start and end of a run.
type Snapshot struct {
	Character  string `json:"character"`
	Experience uint64 `json:"experience"`
	Level      int    `json:"level"`
	Gold       int    `json:"gold"`
}

// Item is a picked-up item listed on a run record.
type Item struct {
	Name    string `json:"name"`
	Quality string `json:"quality"`
}

// Record is one run or session.
type Record struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Character  string    `json:"character"`
	Supervisor string    `json:"supervisor"`
	SessionID  string    `json:"session_id"`
	GameID     string    `json:"game_id"`
	GameName   string    `json:"game_name"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Run        string    `json:"run"`
	Result     string    `json:"result"`
	Error      string    `json:"error,omitempty"`
	DurationMS int64     `json:"duration_ms"`
	Before     *Snapshot `json:"before"`
	After      *Snapshot `json:"after"`
	ItemCount  int       `json:"item_count"`
	Items      []Item    `json:"items"`
}

// RunAggregate summarises runs, overall or for one run name.
type RunAggregate struct {
	Run              string  `json:"run,omitempty"`
	Runs             int     `json:"runs"`
	Successful       int     `json:"successful"`
	Chickens         int     `json:"chickens"`
	Deaths           int     `json:"deaths"`
	Errors           int     `json:"errors"`
	Stuck            int     `json:"stuck"`
	Items            int     `json:"items"`
	AverageDuration  float64 `json:"average_duration_ms,omitempty"`
	MedianDurationMS int64   `json:"median_duration_ms,omitempty"`
}

type Aggregates struct {
	RunAggregate
	ByRun []RunAggregate `json:"by_run"`
}

type Health struct {
	DroppedRecords int `json:"dropped_records"`
	WriteErrors    int `json:"write_errors"`
	PendingRecords int `json:"pending_records"`
}

// QueryResult is the /api/history response.
type QueryResult struct {
	Records    []Record   `json:"records"`
	Sessions   []Record   `json:"sessions"`
	Total      int        `json:"total"`
	Limit      int        `json:"limit"`
	Offset     int        `json:"offset"`
	Aggregates Aggregates `json:"aggregates"`
	Health     Health     `json:"health"`
}

// Filter narrows a query. Zero values mean "any".
type Filter struct {
	Character string
	Run       string
	Result    string
	From, To  time.Time
	Limit     int
	Offset    int
}

// Store is the SQLite-backed history.
type Store struct {
	db     *sql.DB
	mu     sync.Mutex
	health Health

	active map[string]*Record // pending run per supervisor
	sess   map[string]*Record // open session per supervisor
}

const schema = `
CREATE TABLE IF NOT EXISTS records (
 id TEXT PRIMARY KEY, kind TEXT NOT NULL, character TEXT NOT NULL COLLATE NOCASE,
 supervisor TEXT NOT NULL COLLATE NOCASE, started_at INTEGER NOT NULL,
 run TEXT NOT NULL, result TEXT NOT NULL, duration_ms INTEGER NOT NULL,
 item_count INTEGER NOT NULL, payload TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS records_character_time ON records(character, started_at DESC);
CREATE INDEX IF NOT EXISTS records_kind_time ON records(kind, started_at DESC);`

// Open opens (creating if needed) dir/runs.sqlite.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "runs.sqlite")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, active: map[string]*Record{}, sess: map[string]*Record{}}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

var (
	defaultMu    sync.Mutex
	defaultStore *Store
)

// SetDefault installs the process-wide store.
func SetDefault(s *Store) {
	defaultMu.Lock()
	defaultStore = s
	defaultMu.Unlock()
}

// Default returns the process-wide store (nil when history is unavailable;
// every method is nil-safe).
func Default() *Store {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	return defaultStore
}

// StartSession opens a session for a supervisor (idempotent).
func (s *Store) StartSession(supervisor, character string) string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.sess[supervisor]; ok {
		return r.SessionID
	}
	id := uuid.NewString()
	s.sess[supervisor] = &Record{ID: id, Type: KindSession, Character: character, Supervisor: supervisor,
		SessionID: id, StartedAt: time.Now(), Items: []Item{}}
	return id
}

// StopSession closes the supervisor's session and any unfinished run.
func (s *Store) StopSession(supervisor string) {
	if s == nil {
		return
	}
	s.FinishRun(supervisor, ResultStopped, "", nil)
	s.mu.Lock()
	r, ok := s.sess[supervisor]
	delete(s.sess, supervisor)
	s.mu.Unlock()
	if !ok {
		return
	}
	r.FinishedAt = time.Now()
	r.DurationMS = r.FinishedAt.Sub(r.StartedAt).Milliseconds()
	s.write(r)
}

// StartRun begins a run record. An unfinished previous run is closed as stopped.
func (s *Store) StartRun(supervisor, character, run, gameID, gameName string, before Snapshot) {
	if s == nil {
		return
	}
	s.FinishRun(supervisor, ResultStopped, "", nil)
	sessionID := s.StartSession(supervisor, character)
	s.mu.Lock()
	defer s.mu.Unlock()
	b := before
	s.active[supervisor] = &Record{ID: uuid.NewString(), Type: KindRun, Character: character, Supervisor: supervisor,
		SessionID: sessionID, GameID: gameID, GameName: gameName, StartedAt: time.Now(), Run: run, Before: &b, Items: []Item{}}
}

// AddItem lists a picked-up item on the supervisor's current run.
func (s *Store) AddItem(supervisor, name, quality string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.active[supervisor]; ok {
		r.Items = append(r.Items, Item{Name: name, Quality: quality})
		r.ItemCount = len(r.Items)
	}
}

// FinishRun completes the supervisor's current run (no-op when none is open).
func (s *Store) FinishRun(supervisor, result, errMsg string, after *Snapshot) {
	if s == nil {
		return
	}
	s.mu.Lock()
	r, ok := s.active[supervisor]
	delete(s.active, supervisor)
	s.mu.Unlock()
	if !ok {
		return
	}
	r.FinishedAt = time.Now()
	r.DurationMS = r.FinishedAt.Sub(r.StartedAt).Milliseconds()
	r.Result = result
	r.Error = errMsg
	if after != nil {
		a := *after
		r.After = &a
	} else if r.Before != nil {
		a := *r.Before
		r.After = &a
	}
	s.write(r)
}

func (s *Store) write(r *Record) {
	payload, err := json.Marshal(r)
	if err != nil {
		s.countWriteError()
		return
	}
	_, err = s.db.Exec(`INSERT OR REPLACE INTO records(id,kind,character,supervisor,started_at,run,result,duration_ms,item_count,payload)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, r.ID, r.Type, r.Character, r.Supervisor, r.StartedAt.UnixNano(), r.Run, r.Result,
		r.DurationMS, r.ItemCount, string(payload))
	if err != nil {
		s.countWriteError()
	}
}

func (s *Store) countWriteError() {
	s.mu.Lock()
	s.health.WriteErrors++
	s.mu.Unlock()
}

// Query returns run records (newest first), the sessions in range, and the
// aggregates over every matching run (not just the page).
func (s *Store) Query(f Filter) (QueryResult, error) {
	if s == nil {
		return QueryResult{}, errors.New("history unavailable")
	}
	if f.Limit <= 0 {
		f.Limit = 100
	}
	where, args := []string{"1=1"}, []any{}
	if f.Character != "" {
		where = append(where, "character = ?")
		args = append(args, f.Character)
	}
	if !f.From.IsZero() {
		where = append(where, "started_at >= ?")
		args = append(args, f.From.UnixNano())
	}
	if !f.To.IsZero() {
		where = append(where, "started_at <= ?")
		args = append(args, f.To.UnixNano())
	}
	cond := strings.Join(where, " AND ")

	sessions, err := s.load("kind = 'session' AND "+cond, args)
	if err != nil {
		return QueryResult{}, err
	}
	runCond, runArgs := "kind = 'run' AND "+cond, append([]any{}, args...)
	if f.Run != "" {
		runCond += " AND run = ?"
		runArgs = append(runArgs, f.Run)
	}
	if f.Result != "" {
		runCond += " AND result = ?"
		runArgs = append(runArgs, f.Result)
	}
	all, err := s.load(runCond, runArgs)
	if err != nil {
		return QueryResult{}, err
	}

	res := QueryResult{Sessions: sessions, Total: len(all), Limit: f.Limit, Offset: f.Offset, Aggregates: aggregate(all)}
	if f.Offset < len(all) {
		end := f.Offset + f.Limit
		if end > len(all) {
			end = len(all)
		}
		res.Records = all[f.Offset:end]
	}
	if res.Records == nil {
		res.Records = []Record{}
	}
	if res.Sessions == nil {
		res.Sessions = []Record{}
	}
	s.mu.Lock()
	res.Health = s.health
	res.Health.PendingRecords = len(s.active)
	s.mu.Unlock()
	return res, nil
}

func (s *Store) load(cond string, args []any) ([]Record, error) {
	rows, err := s.db.Query("SELECT payload FROM records WHERE "+cond+" ORDER BY started_at DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var r Record
		if json.Unmarshal([]byte(payload), &r) == nil {
			if r.Items == nil {
				r.Items = []Item{}
			}
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

func aggregate(runs []Record) Aggregates {
	var agg Aggregates
	byRun := map[string]*RunAggregate{}
	durations := map[string][]int64{}
	add := func(a *RunAggregate, r Record) {
		a.Runs++
		a.Items += r.ItemCount
		switch r.Result {
		case ResultOK:
			a.Successful++
		case "chicken", "merc chicken":
			a.Chickens++
		case "death":
			a.Deaths++
		case "error":
			a.Errors++
		case ResultStuck:
			a.Stuck++
		}
	}
	for _, r := range runs {
		add(&agg.RunAggregate, r)
		a, ok := byRun[r.Run]
		if !ok {
			a = &RunAggregate{Run: r.Run}
			byRun[r.Run] = a
		}
		add(a, r)
		durations[r.Run] = append(durations[r.Run], r.DurationMS)
	}
	agg.ByRun = []RunAggregate{}
	for name, a := range byRun {
		d := durations[name]
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		var sum int64
		for _, v := range d {
			sum += v
		}
		if len(d) > 0 {
			a.AverageDuration = float64(sum) / float64(len(d))
			a.MedianDurationMS = d[len(d)/2]
		}
		agg.ByRun = append(agg.ByRun, *a)
	}
	sort.Slice(agg.ByRun, func(i, j int) bool { return agg.ByRun[i].Runs > agg.ByRun[j].Runs })
	return agg
}
