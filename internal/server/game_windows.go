package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/hectorgimenez/d2go/pkg/data"
	"github.com/hectorgimenez/d2go/pkg/data/stat"
	"github.com/hectorgimenez/d2go/pkg/memory"

	"d2rm.local/lilith/internal/config"
)

// Game Windows menu: every running game window with the character inside it
// and the profile that matches, so a window can become a profile ("Add") or
// start its bot ("Start bot").

type gameWindow struct {
	PID        uint32 `json:"pid"`
	Title      string `json:"title"`
	Character  string `json:"character"`
	Class      string `json:"class,omitempty"`
	Level      int    `json:"level,omitempty"`
	InGame     bool   `json:"inGame"`
	Supervisor string `json:"supervisor,omitempty"` // matching profile
	Running    bool   `json:"running"`              // a bot is attached to this window
}

var (
	windowReadersMu sync.Mutex
	windowReaders   = map[uint32]*memory.GameReader{}
)

// windowReader returns a cached read-only reader for a game process.
func windowReader(pid uint32) (*memory.GameReader, error) {
	windowReadersMu.Lock()
	defer windowReadersMu.Unlock()
	if gr, ok := windowReaders[pid]; ok {
		return gr, nil
	}
	p, err := memory.NewProcessForPID(pid)
	if err != nil {
		return nil, err
	}
	gr := memory.NewGameReader(p)
	windowReaders[pid] = gr
	return gr, nil
}

func dropWindowReaders(alive map[uint32]bool) {
	windowReadersMu.Lock()
	defer windowReadersMu.Unlock()
	for pid, gr := range windowReaders {
		if !alive[pid] {
			_ = gr.Process.Close()
			delete(windowReaders, pid)
		}
	}
}

var classNames = map[data.Class]string{
	data.Amazon: "amazon", data.Sorceress: "sorceress", data.Necromancer: "necromancer", data.Paladin: "paladin",
	data.Barbarian: "barbarian", data.Druid: "druid", data.Assassin: "assassin", data.Warlock: "warlock",
}

// readWindowCharacter reads who is in a window: the in-game player, or the
// character selected on the character screen.
func readWindowCharacter(pid uint32) (w gameWindow) {
	defer func() { _ = recover() }() // a half-loaded game must not break the list
	gr, err := windowReader(pid)
	if err != nil {
		return
	}
	if gr.InGame() {
		pu := gr.GetData().PlayerUnit
		w.InGame, w.Character, w.Class = true, pu.Name, classNames[pu.Class]
		if lvl, ok := pu.FindStat(stat.Level, 0); ok {
			w.Level = lvl.Value
		}
		return
	}
	w.Character = strings.TrimSpace(gr.GetSelectedCharacterName())
	return
}

func (s *HttpServer) gameWindowsAPI(w http.ResponseWriter, _ *http.Request) {
	procs, err := getRunningProcesses(s.logger)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	attached := map[uint32]string{}
	for _, name := range config.OrderedSupervisors() {
		if ctx := s.manager.GetContext(name); ctx != nil && ctx.GameReader != nil && ctx.GameReader.Process != nil {
			attached[ctx.GameReader.Process.GetPID()] = name
		}
	}
	alive := map[uint32]bool{}
	out := make([]gameWindow, 0, len(procs))
	for _, p := range procs {
		alive[p.PID] = true
		gw := readWindowCharacter(p.PID)
		gw.PID, gw.Title = p.PID, p.WindowTitle
		if sup, ok := attached[p.PID]; ok {
			gw.Supervisor, gw.Running = sup, true
		} else if gw.Character != "" {
			gw.Supervisor = profileForCharacter(gw.Character)
		}
		out = append(out, gw)
	}
	dropWindowReaders(alive)
	writeJSON(w, http.StatusOK, out)
}

// profileForCharacter finds the profile whose characterName (or folder name)
// is this character.
func profileForCharacter(name string) string {
	for _, sup := range config.OrderedSupervisors() {
		if cfg, ok := config.GetCharacter(sup); ok && strings.EqualFold(cfg.CharacterName, name) {
			return sup
		}
	}
	for _, sup := range config.OrderedSupervisors() {
		if strings.EqualFold(sup, name) {
			return sup
		}
	}
	return ""
}

// levelingBuild is the leveling build for each class; farming builds for
// characters level 75 and up come from the class alias in the character
// package (paladin → hammerdin and so on).
var levelingBuild = map[string]string{
	"amazon": "amazon_leveling", "sorceress": "sorceress_leveling", "necromancer": "necromancer", "paladin": "paladin",
	"barbarian": "barb_leveling", "druid": "druid_leveling", "assassin": "assassin", "warlock": "warlock_leveling",
}

// gameWindowAddAPI creates a profile for the character in a game window.
func (s *HttpServer) gameWindowAddAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		PID uint32 `json:"pid"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.PID == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	gw := readWindowCharacter(body.PID)
	if gw.Character == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Could not read the character in that window. Load the character, then try again."})
		return
	}
	if sup := profileForCharacter(gw.Character); sup != "" {
		writeJSON(w, http.StatusOK, map[string]any{"supervisor": sup, "created": false})
		return
	}
	if err := config.CreateFromTemplate(gw.Character); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cfg, ok := config.GetCharacter(gw.Character)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "profile was not created"})
		return
	}
	cfg.CharacterName = gw.Character
	if gw.Class != "" {
		if gw.Level > 0 && gw.Level < 75 {
			cfg.Character.Class = levelingBuild[gw.Class]
			cfg.Game.Runs = []config.Run{config.Run("leveling")}
		} else {
			cfg.Character.Class = gw.Class
		}
	}
	if err := config.SaveSupervisorConfig(gw.Character, cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.logger.Info(fmt.Sprintf("Created profile %s from game window PID %d (%s, level %d)", gw.Character, body.PID, gw.Class, gw.Level))
	writeJSON(w, http.StatusOK, map[string]any{"supervisor": gw.Character, "created": true})
}
