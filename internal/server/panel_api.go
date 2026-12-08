package server

import (
	"encoding/json"
	"errors"
	"github.com/lxn/win"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"d2rm.local/lilith/internal/bot"
	"d2rm.local/lilith/internal/config"
	"d2rm.local/lilith/internal/history"
	"d2rm.local/lilith/internal/remote/droplog"
)

// Endpoints the Lilith panel uses on top of the base API.

func (s *HttpServer) registerPanelAPI() {
	http.HandleFunc("/api/version", s.versionAPI)
	http.HandleFunc("/api/history", s.historyAPI)
	http.HandleFunc("/api/item-history", s.itemHistoryAPI)
	http.HandleFunc("/api/d2lod/status", s.d2lodStatusAPI)
	http.HandleFunc("/api/d2lod/detect", s.d2lodDetectAPI)
	http.HandleFunc("/api/game-windows", s.gameWindowsAPI)
	http.HandleFunc("/api/game-windows/add", s.gameWindowAddAPI)
	http.HandleFunc("/api/report", s.reportAPI)
	http.HandleFunc("/api/report/open", s.reportOpenAPI)
	http.HandleFunc("/api/game-install", s.gameInstallAPI)
	http.HandleFunc("/api/supervisors/next-runs", s.nextRunsAPI)
	http.HandleFunc("/api/supervisors/build", s.buildAPI)
	http.HandleFunc("/api/build-readiness", s.buildReadinessAPI)
	http.HandleFunc("/api/itemfilter", s.itemFilterAPI)
	http.HandleFunc("/api/terror-zones/toggle", s.terrorZonesToggleAPI)
	http.HandleFunc("/api/launch-region", s.launchRegionAPI)
	http.HandleFunc("/api/window/preview", s.windowPreviewAPI)
	http.HandleFunc("/api/runewords/planner", s.runewordPlannerAPI)
	http.HandleFunc("/api/pickit/overview", s.pickitOverviewAPI)
	http.HandleFunc("/api/pickit/check", s.pickitCheckAPI)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *HttpServer) versionAPI(w http.ResponseWriter, _ *http.Request) {
	v, _ := currentVersion()
	build := v.CommitHash
	if len(build) > 7 {
		build = build[:7]
	}
	writeJSON(w, http.StatusOK, map[string]string{"version": config.Version, "build": build, "game": config.Version})
}

// historyAPI serves run history: ?character=&run=&result=&from=&to=&limit=&offset=
func (s *HttpServer) historyAPI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := history.Filter{Character: q.Get("character"), Run: q.Get("run"), Result: q.Get("result")}
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Offset, _ = strconv.Atoi(q.Get("offset"))
	f.From = parseTimeParam(q.Get("from"))
	f.To = parseTimeParam(q.Get("to"))
	res, err := history.Default().Query(f)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func parseTimeParam(v string) time.Time {
	if v == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t
		}
	}
	if ms, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}

type itemEvent struct {
	Time    time.Time `json:"time"`
	Outcome string    `json:"outcome"`
	Reason  string    `json:"reason,omitempty"`
}

type itemHistoryRow struct {
	Name       string      `json:"name"`
	Quality    string      `json:"quality"`
	ImageName  string      `json:"imageName"`
	Character  string      `json:"character"`
	Supervisor string      `json:"supervisor"`
	Time       time.Time   `json:"time"`
	Stats      []string    `json:"stats"`
	Events     []itemEvent `json:"events"`
}

// itemHistoryAPI folds the droplog lines into one row per item instance with
// its lifecycle events (picked up → identified → kept → stashed, or sold).
func (s *HttpServer) itemHistoryAPI(w http.ResponseWriter, r *http.Request) {
	from, to := parseTimeParam(r.URL.Query().Get("from")), parseTimeParam(r.URL.Query().Get("to"))
	records, err := droplog.ReadAll(s.dropLogDir())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"records": []itemHistoryRow{}, "total": 0})
		return
	}
	type key struct {
		sup, game string
		unit      uint32
	}
	rows := map[key]*itemHistoryRow{}
	var order []key
	for _, rec := range records {
		if (!from.IsZero() && rec.Time.Before(from)) || (!to.IsZero() && rec.Time.After(to)) {
			continue
		}
		it := rec.Drop.Item
		k := key{rec.Supervisor, rec.GameID, uint32(it.UnitID)}
		if rec.GameID == "" { // legacy stash-only lines: one row each
			k.game = rec.Time.String()
		}
		row, ok := rows[k]
		if !ok {
			row = &itemHistoryRow{Name: string(it.Name), Quality: it.Quality.ToString(), ImageName: string(it.Name) + ".webp",
				Character: rec.Character, Supervisor: rec.Supervisor, Time: rec.Time, Stats: statsToStrings(it.Stats)}
			rows[k] = row
			order = append(order, k)
		}
		outcome := rec.Outcome
		if outcome == "" {
			outcome = "stashed"
		}
		row.Events = append(row.Events, itemEvent{Time: rec.Time, Outcome: outcome, Reason: rec.Reason})
		if rec.Time.After(row.Time) {
			row.Time = rec.Time
		}
	}
	out := make([]itemHistoryRow, 0, len(order))
	for _, k := range order {
		out = append(out, *rows[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	writeJSON(w, http.StatusOK, map[string]any{"records": out, "total": len(out)})
}

func (s *HttpServer) dropLogDir() string {
	base := config.Lilith.LogSaveDirectory
	if base == "" {
		base = "logs"
	}
	return filepath.Join(base, "droplogs")
}

// d2lodStatusAPI reports whether the LoD 1.13c map files are present.
func (s *HttpServer) d2lodStatusAPI(w http.ResponseWriter, _ *http.Request) {
	folder := config.Lilith.D2LoDPath
	if folder == "" {
		folder, _ = filepath.Abs(filepath.Join("tools", "d2lod"))
	}
	_, err := os.Stat(filepath.Join(folder, "d2data.mpq"))
	writeJSON(w, http.StatusOK, map[string]any{"found": err == nil, "folder": folder})
}

// gameInstallAPI describes the character's game install (Battle.net vs Steam).
func (s *HttpServer) gameInstallAPI(w http.ResponseWriter, r *http.Request) {
	path := config.Lilith.D2RPath
	if cfg, ok := config.GetCharacter(r.URL.Query().Get("supervisor")); ok && cfg.D2RPath != "" {
		path = cfg.D2RPath
	}
	platform, version := "unknown", ""
	if _, err := os.Stat(filepath.Join(path, ".build.info")); err == nil {
		platform = "battlenet"
	}
	if _, err := os.Stat(filepath.Join(path, "steam_api64.dll")); err == nil {
		platform = "steam"
	}
	if v, err := fileVersionString(filepath.Join(path, "D2R.exe")); err == nil {
		version = v
	}
	writeJSON(w, http.StatusOK, map[string]any{"platform": platform, "version": version, "regionManagedByLauncher": platform == "battlenet"})
}

// nextRunsAPI: GET lists the configured runs, the pending override and all
// choices; POST {supervisor, runs} schedules runs for the next game.
func (s *HttpServer) nextRunsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			Supervisor string   `json:"supervisor"`
			Runs       []string `json:"runs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Supervisor == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing supervisor parameter"})
			return
		}
		for _, run := range body.Runs {
			if _, ok := config.AvailableRuns[config.Run(run)]; !ok {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown run: " + run})
				return
			}
		}
		bot.SetNextRuns(body.Supervisor, body.Runs)
		writeJSON(w, http.StatusOK, map[string]any{"supervisor": body.Supervisor, "pending": bot.GetNextRuns(body.Supervisor)})
		return
	}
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
	configured := make([]string, 0, len(cfg.Game.Runs))
	for _, run := range cfg.Game.Runs {
		configured = append(configured, string(run))
	}
	type choice struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	choices := make([]choice, 0, len(config.AvailableRuns))
	for run := range config.AvailableRuns {
		choices = append(choices, choice{ID: string(run), Name: string(run)})
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].Name < choices[j].Name })
	var pending any
	if p := bot.GetNextRuns(sup); len(p) > 0 {
		pending = p
	}
	writeJSON(w, http.StatusOK, map[string]any{"supervisor": sup, "configured": configured, "effective": nil, "pending": pending, "choices": choices})
}

// characterBuilds is the dashboard build list (id -> label, grouped), kept in
// sync with the character settings page. The leveling builds carry the whole
// progression arc (and the SoloPlay route); the rest are endgame builds.
var characterBuilds = []struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
}{
	{"paladin", "Paladin (Leveling)", "Leveling"},
	{"sorceress_leveling", "Sorceress (Leveling)", "Leveling"},
	{"necromancer", "Necromancer (Leveling)", "Leveling"},
	{"assassin", "Assassin (Leveling)", "Leveling"},
	{"barb_leveling", "Barbarian (Leveling)", "Leveling"},
	{"druid_leveling", "Druid (Leveling)", "Leveling"},
	{"amazon_leveling", "Amazon (Leveling)", "Leveling"},
	{"warlock_leveling", "Warlock (Leveling)", "Leveling"},
	{"hammerdin", "Hammer Paladin", "Paladin"},
	{"foh", "FOH Paladin", "Paladin"},
	{"dragondin", "Dragondin", "Paladin"},
	{"smiter", "Smiter (Ubers)", "Paladin"},
	{"sorceress", "Blizzard Sorceress", "Sorceress"},
	{"nova", "Nova Sorceress", "Sorceress"},
	{"hydraorb", "Hydra Orb Sorceress", "Sorceress"},
	{"lightsorc", "Lightning Sorceress", "Sorceress"},
	{"fireballsorc", "Fireball Sorceress", "Sorceress"},
	{"trapsin", "Lightning Trapsin", "Assassin"},
	{"mosaic", "Mosaic Assassin", "Assassin"},
	{"winddruid", "Tornado Druid", "Druid"},
	{"javazon", "Javazon", "Amazon"},
	{"berserker", "Berserk Barbarian", "Barbarian"},
	{"warcry_barb", "Warcry Barbarian", "Barbarian"},
	{"whirlwind_barb", "Whirlwind Barbarian", "Barbarian"},
	{"abyss_warlock", "Abyss Warlock", "Warlock"},
	{"blades_warlock", "Blades Warlock", "Warlock"},
	{"mule", "Mule", "Other"},
}

// supervisorRunning reports whether a supervisor has a live bot (so a build
// change needs a restart to take effect, rather than just a Start).
func (s *HttpServer) supervisorRunning(sup string) bool {
	switch s.manager.Status(sup).SupervisorStatus {
	case bot.InGame, bot.Starting, bot.Paused:
		return true
	}
	return false
}

// buildAPI: GET ?supervisor=X lists the build choices and the current build;
// POST {supervisor, class} changes the build. The combat character is created
// when the supervisor starts, so a running supervisor must be restarted for the
// change to apply; the response reports whether it is running so the dashboard
// can offer a one-click restart.
func (s *HttpServer) buildAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			Supervisor string `json:"supervisor"`
			Class      string `json:"class"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Supervisor == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing supervisor parameter"})
			return
		}
		valid := false
		for _, b := range characterBuilds {
			if b.ID == body.Class {
				valid = true
				break
			}
		}
		if !valid {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown build: " + body.Class})
			return
		}
		if _, err := applyConfigChanges(body.Supervisor, map[string]any{"character.class": body.Class}); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"supervisor": body.Supervisor, "class": body.Class, "running": s.supervisorRunning(body.Supervisor)})
		return
	}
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
	writeJSON(w, http.StatusOK, map[string]any{"supervisor": sup, "current": cfg.Character.Class, "choices": characterBuilds, "running": s.supervisorRunning(sup)})
}

// terrorZonesToggleAPI flips the dashboard's Terror Zones switch.
func (s *HttpServer) terrorZonesToggleAPI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Character string `json:"character"`
		Enabled   bool   `json:"enabled"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&body) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	cfg, ok := config.GetCharacter(body.Character)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown character"})
		return
	}
	enabled := body.Enabled
	cfg.Game.TerrorZonesEnabled = &enabled
	if err := config.SaveSupervisorConfig(body.Character, cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"character": body.Character, "enabled": enabled})
}

// launchRegionAPI stores the Battle.net region the character launches into.
func (s *HttpServer) launchRegionAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Character string `json:"character"`
		Region    string `json:"region"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	cfg, ok := config.GetCharacter(body.Character)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown character"})
		return
	}
	if !IsLaunchRegion(body.Region) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown region"})
		return
	}
	if s.manager.GetContext(body.Character) != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "region_in_launcher"})
		return
	}
	cfg.CommandLineArgs = withLaunchRegion(cfg.CommandLineArgs, body.Region)
	if err := config.SaveSupervisorConfig(body.Character, cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"character": body.Character, "region": body.Region})
}

// windowPreviewAPI returns a JPEG of a running character's game window.
func (s *HttpServer) windowPreviewAPI(w http.ResponseWriter, r *http.Request) {
	sup := r.URL.Query().Get("supervisor")
	if sup == "" {
		for _, name := range config.OrderedSupervisors() {
			if s.manager.GetContext(name) != nil {
				sup = name
				break
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	if ctx := s.manager.GetContext(sup); ctx != nil && ctx.GameReader != nil && ctx.GameReader.HWND != 0 && win.IsIconic(ctx.GameReader.HWND) {
		w.Header().Set("X-Preview-State", "minimized")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	img, err := s.captureWindow(sup)
	if err != nil {
		w.Header().Set("X-Preview-State", "none")
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Preview-State", "active")
	w.Header().Set("X-Preview-Supervisor", sup)
	_ = jpeg.Encode(w, img, &jpeg.Options{Quality: 70})
}

func (s *HttpServer) captureWindow(sup string) (image.Image, error) {
	ctx := s.manager.GetContext(sup)
	if sup == "" || ctx == nil || ctx.GameReader == nil {
		return nil, errors.New("no running game window")
	}
	img := ctx.GameReader.Screenshot()
	if img == nil {
		return nil, errors.New("capture failed")
	}
	return img, nil
}

// Battle.net launch regions, passed to the client as -address.
var launchRegions = []string{"us.actual.battle.net", "eu.actual.battle.net", "kr.actual.battle.net"}

func IsLaunchRegion(region string) bool {
	for _, r := range launchRegions {
		if r == region {
			return true
		}
	}
	return false
}

// withLaunchRegion sets (or replaces) the -address argument.
func withLaunchRegion(args, region string) string {
	fields := strings.Fields(args)
	out := make([]string, 0, len(fields)+2)
	for i := 0; i < len(fields); i++ {
		if strings.EqualFold(fields[i], "-address") {
			i++ // skip its value
			continue
		}
		out = append(out, fields[i])
	}
	return strings.TrimSpace(strings.Join(append(out, "-address", region), " "))
}

// launchRegionOf reads the -address argument (empty when unset).
func launchRegionOf(args string) string {
	fields := strings.Fields(args)
	for i := 0; i+1 < len(fields); i++ {
		if strings.EqualFold(fields[i], "-address") {
			return fields[i+1]
		}
	}
	return ""
}

func panelNoHD(supervisors []string) map[string]bool {
	out := map[string]bool{}
	for _, name := range supervisors {
		if cfg, ok := config.GetCharacter(name); ok {
			out[name] = hasNoHDMod(cfg.CommandLineArgs)
		}
	}
	return out
}

func panelLaunchRegions(supervisors []string) map[string]string {
	out := map[string]string{}
	for _, name := range supervisors {
		if cfg, ok := config.GetCharacter(name); ok {
			out[name] = launchRegionOf(cfg.CommandLineArgs)
		}
	}
	return out
}

func panelTerrorZones(supervisors []string) map[string]*bool {
	out := map[string]*bool{}
	for _, name := range supervisors {
		if cfg, ok := config.GetCharacter(name); ok {
			out[name] = cfg.Game.TerrorZonesEnabled
		}
	}
	return out
}
