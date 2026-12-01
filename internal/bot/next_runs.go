package bot

import "sync"

// Runs chosen on the dashboard ("Next route → Apply") replace the configured
// run list for the supervisor's next game only.
var nextRuns = struct {
	sync.Mutex
	m map[string][]string
}{m: map[string][]string{}}

// SetNextRuns schedules runs for the supervisor's next game (nil clears).
func SetNextRuns(supervisor string, runs []string) {
	nextRuns.Lock()
	defer nextRuns.Unlock()
	if len(runs) == 0 {
		delete(nextRuns.m, supervisor)
		return
	}
	nextRuns.m[supervisor] = append([]string(nil), runs...)
}

// GetNextRuns returns the pending override without consuming it.
func GetNextRuns(supervisor string) []string {
	nextRuns.Lock()
	defer nextRuns.Unlock()
	return append([]string(nil), nextRuns.m[supervisor]...)
}

// ConsumeNextRuns returns and clears the pending override.
func ConsumeNextRuns(supervisor string) []string {
	nextRuns.Lock()
	defer nextRuns.Unlock()
	r := nextRuns.m[supervisor]
	delete(nextRuns.m, supervisor)
	return r
}
