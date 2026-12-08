package server

import (
	"fmt"
	"net/http"
	"strings"

	"d2rm.local/lilith/internal/config"

	"github.com/hectorgimenez/d2go/pkg/data/difficulty"
	"github.com/hectorgimenez/d2go/pkg/data/skill"
	"github.com/hectorgimenez/d2go/pkg/data/stat"
)

type readinessIssue struct {
	Level string `json:"level"` // "error" | "warn"
	Msg   string `json:"msg"`
}

// buildReadinessAPI reports whether a character is set up to run, catching the
// common config mistakes before a game is started: no build/route, a bad
// difficulty for the character's level (e.g. a fresh character set to Hell,
// which can only create Normal games), and -- while running -- missing skill
// key bindings. GET /api/build-readiness?supervisor=<name>.
func (s *HttpServer) buildReadinessAPI(w http.ResponseWriter, r *http.Request) {
	sup := r.URL.Query().Get("supervisor")
	if sup == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing supervisor parameter"})
		return
	}
	cfg, ok := config.GetCharacter(sup)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown supervisor"})
		return
	}

	var issues []readinessIssue
	add := func(level, msg string) { issues = append(issues, readinessIssue{Level: level, Msg: msg}) }

	// --- config checks (always available) ---
	if strings.TrimSpace(cfg.Character.Class) == "" {
		add("error", "No build/class selected.")
	}
	if len(cfg.Game.Runs) == 0 {
		add("error", "No runs/route configured.")
	}
	switch cfg.Game.Difficulty {
	case difficulty.Normal, difficulty.Nightmare, difficulty.Hell:
	default:
		add("error", "Difficulty is not set to Normal, Nightmare or Hell.")
	}

	// --- live checks (only meaningful while the supervisor is running) ---
	running := s.supervisorRunning(sup)
	if running {
		if d := s.manager.GetData(sup); d != nil {
			if lvl, found := d.PlayerUnit.FindStat(stat.Level, 0); found && lvl.Value > 0 {
				switch cfg.Game.Difficulty {
				case difficulty.Hell:
					if lvl.Value < 40 {
						add("error", fmt.Sprintf("Level %d is far too low for Hell. A fresh character can only create Normal games, so the game/map will mismatch.", lvl.Value))
					}
				case difficulty.Nightmare:
					if lvl.Value < 18 {
						add("warn", fmt.Sprintf("Level %d is low for Nightmare.", lvl.Value))
					}
				}
			}
		}
		if ctx := s.manager.GetContext(sup); ctx != nil && ctx.Char != nil {
			if missing := ctx.Char.CheckKeyBindings(); len(missing) > 0 {
				names := make([]string, 0, len(missing))
				for _, id := range missing {
					if n, ok := skill.SkillNames[id]; ok {
						names = append(names, n)
					}
				}
				add("error", "Missing skill key bindings: "+strings.Join(names, ", "))
			}
		}
	}

	ready := true
	for _, i := range issues {
		if i.Level == "error" {
			ready = false
		}
	}
	if issues == nil {
		issues = []readinessIssue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"supervisor": sup, "ready": ready, "running": running, "issues": issues,
	})
}
