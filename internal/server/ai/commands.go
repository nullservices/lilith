package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Direct chat commands run without the model: start/stop/pause <name|all>,
// watch/unwatch <name|all>, "what do you remember", "forget <n>".
// Watched characters produce signals (run results, deaths, chickens, kept
// drops) that the chat panel polls and shows as assistant messages.

// Signal is one event shown in the chat for a watched character.
type Signal struct {
	Revision  int64     `json:"revision"`
	Time      time.Time `json:"time"`
	Character string    `json:"character"`
	Kind      string    `json:"kind"` // run / death / chicken / error / drop
	Text      string    `json:"text"`
}

type signalHub struct {
	mu       sync.Mutex
	revision int64
	signals  []Signal
	watched  map[string]bool // "*" = all characters
}

var hub = &signalHub{watched: map[string]bool{}}

func (h *signalHub) watching(character string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.watched["*"] || h.watched[strings.ToLower(character)]
}

// Publish records a signal when the character is watched (drops are kept
// for the drop-alert list either way).
func Publish(character, kind, text string) {
	if kind != "drop" && !hub.watching(character) {
		return
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	hub.revision++
	hub.signals = append(hub.signals, Signal{Revision: hub.revision, Time: time.Now(), Character: character, Kind: kind, Text: text})
	if len(hub.signals) > 300 {
		hub.signals = hub.signals[len(hub.signals)-300:]
	}
}

// Signals returns watched-character signals newer than `since`.
func Signals(since int64) (int64, []Signal, []string) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	out := []Signal{}
	for _, s := range hub.signals {
		watched := hub.watched["*"] || hub.watched[strings.ToLower(s.Character)]
		if s.Revision > since && (s.Kind != "drop" || watched) {
			out = append(out, s)
		}
	}
	watched := make([]string, 0, len(hub.watched))
	for k := range hub.watched {
		watched = append(watched, k)
	}
	slices.Sort(watched)
	return hub.revision, out, watched
}

// DropAlerts returns the most recent kept drops (newest first).
func DropAlerts(limit int) []Signal {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	out := []Signal{}
	for i := len(hub.signals) - 1; i >= 0 && len(out) < limit; i-- {
		if hub.signals[i].Kind == "drop" {
			out = append(out, hub.signals[i])
		}
	}
	return out
}

func (s *Store) watchPath() string { return s.dir + string(os.PathSeparator) + "ai_watch.json" }

func (s *Store) loadWatch() {
	var list []string
	if b, err := os.ReadFile(s.watchPath()); err == nil && json.Unmarshal(b, &list) == nil {
		hub.mu.Lock()
		for _, n := range list {
			hub.watched[n] = true
		}
		hub.mu.Unlock()
	}
}

func (s *Store) saveWatch() {
	_, _, list := Signals(1 << 62)
	b, _ := json.Marshal(list)
	_ = os.WriteFile(s.watchPath(), b, 0o644)
}

func (s *Store) forget(character string, n int) error {
	notes := s.Memory(character)
	if n < 1 || n > len(notes) {
		return fmt.Errorf("there is no note %d", n)
	}
	notes = append(notes[:n-1], notes[n:]...)
	b, _ := json.MarshalIndent(notes, "", "  ")
	return os.WriteFile(s.memoryPath(character), b, 0o644)
}

// direct handles a direct command; ok=false means "ask the model".
func (a *Assistant) direct(ctx context.Context, prompt, current string) (reply string, ok bool) {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(prompt)))
	if len(words) == 0 {
		return "", false
	}
	text := strings.Join(words, " ")
	switch {
	case text == "what do you remember" || text == "what do you remember?":
		notes := a.Store.Memory(current)
		if len(notes) == 0 {
			return "I have no notes for " + nameOr(current) + ". Save one with `remember: …`.", true
		}
		var b strings.Builder
		b.WriteString("Notes for " + nameOr(current) + ":\n")
		for i, n := range notes {
			fmt.Fprintf(&b, "%d. %s\n", i+1, n)
		}
		b.WriteString("\nRemove one with `forget <number>`.")
		return b.String(), true
	case len(words) == 2 && words[0] == "forget":
		n, err := strconv.Atoi(words[1])
		if err != nil {
			return "", false
		}
		if err := a.Store.forget(current, n); err != nil {
			return err.Error(), true
		}
		a.record("forget", words[1])
		return fmt.Sprintf("Note %d forgotten.", n), true
	}
	if len(words) != 2 {
		return "", false
	}
	verb, target := words[0], words[1]
	names := a.characterNames()
	var targets []string
	if target == "all" {
		targets = names
	} else {
		for _, n := range names {
			if strings.EqualFold(n, target) {
				targets = []string{n}
			}
		}
	}
	switch verb {
	case "start", "stop", "pause":
		if len(targets) == 0 {
			return "", false // not a character name: let the model answer
		}
		var done []string
		for _, n := range targets {
			if _, err := a.Hooks.Execute(ctx, n, "run_bot_command", map[string]any{"command": verb, "character": n}); err != nil {
				done = append(done, n+" ("+err.Error()+")")
				continue
			}
			done = append(done, n)
		}
		a.record(verb+" bots", strings.Join(done, ", "))
		past := map[string]string{"start": "Starting", "stop": "Stopping", "pause": "Pausing/resuming"}[verb]
		return past + ": " + strings.Join(done, ", ") + ".", true
	case "watch", "unwatch":
		if target != "all" && len(targets) == 0 {
			return "", false
		}
		key := "*"
		if target != "all" {
			key = strings.ToLower(targets[0])
		}
		hub.mu.Lock()
		if verb == "watch" {
			hub.watched[key] = true
		} else if key == "*" {
			hub.watched = map[string]bool{}
		} else {
			delete(hub.watched, key)
		}
		hub.mu.Unlock()
		a.Store.saveWatch()
		a.record(verb, target)
		if verb == "watch" {
			return "Watching " + map[bool]string{true: "all characters", false: targets[0]}[key == "*"] + ": run results, deaths, chickens and kept drops will appear here.", true
		}
		return "Stopped watching " + map[bool]string{true: "all characters", false: targets[0]}[key == "*"] + ".", true
	}
	return "", false
}

func nameOr(c string) string {
	if c == "" {
		return "all characters"
	}
	return c
}

func (a *Assistant) characterNames() []string {
	if a.Hooks.Names != nil {
		return a.Hooks.Names()
	}
	return nil
}
