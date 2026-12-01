package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"d2rm.local/lilith/internal/action"
	"d2rm.local/lilith/internal/bot"
	"d2rm.local/lilith/internal/config"
	"d2rm.local/lilith/internal/event"
	"d2rm.local/lilith/internal/gamekb"
	"d2rm.local/lilith/internal/history"
	"d2rm.local/lilith/internal/remote/droplog"
	"d2rm.local/lilith/internal/server/ai"
)

func (s *HttpServer) registerAIAPI() {
	store := ai.NewStore("config")
	s.assistant = ai.New(store, ai.Hooks{Tools: aiTools(), Execute: s.executeAITool, Names: config.OrderedSupervisors})
	s.kb = gamekb.New()

	http.HandleFunc("/api/ai/settings", s.aiSettingsAPI)
	http.HandleFunc("/api/ai/models", s.aiModelsAPI)
	http.HandleFunc("/api/ai/model-names", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"names": map[string]string{}})
	})
	http.HandleFunc("/api/ai/quota", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]any{"quota": ai.CurrentQuota()}) })
	http.HandleFunc("/api/ai/test-connection", s.aiTestConnectionAPI)
	http.HandleFunc("/api/ai/chat", s.aiChatAPI)
	http.HandleFunc("/api/ai/conversations", s.aiConversationsAPI)
	http.HandleFunc("/api/ai/conversations/", s.aiConversationAPI)
	http.HandleFunc("/api/ai/journal", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.assistant.Journal()) })
	http.HandleFunc("/api/ai/signals", func(w http.ResponseWriter, r *http.Request) {
		since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		rev, list, watched := ai.Signals(since)
		writeJSON(w, 200, map[string]any{"revision": rev, "signals": list, "watched": watched})
	})
	http.HandleFunc("/api/ai/drop-alerts", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, ai.DropAlerts(50)) })
	http.HandleFunc("/api/ai/screenshot", s.aiScreenshotAPI)
	http.HandleFunc("/api/ai/images/", s.aiImageAPI)
	http.HandleFunc("/api/ai/proposals/", s.aiProposalAPI)
}

func (s *HttpServer) aiSettingsAPI(w http.ResponseWriter, r *http.Request) {
	store := s.assistant.Store
	if r.Method == http.MethodPost {
		var body struct {
			Provider string `json:"provider"`
			APIURL   string `json:"apiUrl"`
			Model    string `json:"model"`
			APIKey   string `json:"apiKey"`
			Disabled bool   `json:"disabled"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
			return
		}
		st, err := store.SaveSettings(ai.Settings{Provider: body.Provider, APIURL: body.APIURL, Model: body.Model, Disabled: body.Disabled}, body.APIKey)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, st.Public())
		return
	}
	writeJSON(w, http.StatusOK, store.LoadSettings().Public())
}

func (s *HttpServer) aiModelsAPI(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	models, err := ai.ListModels(ctx, s.assistant.Store.LoadSettings())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"error": err.Error(), "models": []string{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (s *HttpServer) aiTestConnectionAPI(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	st := s.assistant.Store.LoadSettings()
	if ai.IsACPProvider(st.Provider) {
		ctx2, cancel2 := context.WithTimeout(r.Context(), 90*time.Second) // CLI agents start slowly
		defer cancel2()
		if err := ai.TestACP(ctx2, st.Provider); err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": st.Provider, "model": "local agent"})
		return
	}
	if _, err := ai.ListModels(ctx, st); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": st.Provider, "model": st.Model})
}

// aiChatAPI streams the answer as server-sent events ("data: {json}").
func (s *HttpServer) aiChatAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ConversationID string `json:"conversation_id"`
		Prompt         string `json:"prompt"`
		ImageID        string `json:"image_id"`
		ImageData      string `json:"image_data"`
		Character      string `json:"character"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	if body.ImageID != "" {
		if b, err := os.ReadFile(filepath.Join("config", "ai_images", filepath.Base(body.ImageID)+".jpg")); err == nil {
			body.ImageData = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	emit := func(ev ai.Event) {
		b, _ := json.Marshal(ev)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if flusher != nil {
			flusher.Flush()
		}
	}
	if err := s.assistant.Chat(r.Context(), body.ConversationID, body.Character, body.Prompt, body.ImageData, emit); err != nil {
		emit(ai.Event{Type: "error", Error: err.Error()})
	}
	emit(ai.Event{Type: "done"})
}

func (s *HttpServer) aiConversationsAPI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.assistant.Store.ListConversations(r.URL.Query().Get("q")))
}

func (s *HttpServer) aiConversationAPI(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/ai/conversations/")
	if r.Method == http.MethodDelete {
		if err := s.assistant.Store.DeleteConversation(id); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	c, err := s.assistant.Store.LoadConversation(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// aiScreenshotAPI captures the active character's game window for the chat.
func (s *HttpServer) aiScreenshotAPI(w http.ResponseWriter, r *http.Request) {
	sup := r.URL.Query().Get("supervisor")
	if sup == "" || sup == "active" {
		for _, name := range config.OrderedSupervisors() {
			if s.manager.GetContext(name) != nil {
				sup = name
				break
			}
		}
	}
	img, err := s.captureWindow(sup)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "no running game window"})
		return
	}
	id := uuid.NewString()
	f, err := os.Create(filepath.Join("config", "ai_images", id+".jpg"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	_ = jpeg.Encode(f, img, &jpeg.Options{Quality: 80})
	f.Close()
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "url": "/api/ai/images/" + id})
}

func (s *HttpServer) aiImageAPI(w http.ResponseWriter, r *http.Request) {
	id := filepath.Base(strings.TrimPrefix(r.URL.Path, "/api/ai/images/"))
	http.ServeFile(w, r, filepath.Join("config", "ai_images", id+".jpg"))
}

// aiProposalAPI: GET /api/ai/proposals/{id}; POST …/{id}/accept|decline|revert.
func (s *HttpServer) aiProposalAPI(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/ai/proposals/"), "/"), "/")
	p, err := s.assistant.Store.LoadProposal(parts[0])
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "proposal not found"})
		return
	}
	if len(parts) < 2 || r.Method != http.MethodPost {
		writeJSON(w, http.StatusOK, p)
		return
	}
	switch parts[1] {
	case "accept":
		err = s.acceptProposal(p)
	case "decline":
		p.Status = "declined"
	case "revert":
		err = s.revertProposal(p)
	default:
		err = fmt.Errorf("unknown action %q", parts[1])
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_ = s.assistant.Store.SaveProposal(p)
	writeJSON(w, http.StatusOK, p)
}

func (s *HttpServer) acceptProposal(p *ai.Proposal) error {
	if p.Status != "pending" {
		return fmt.Errorf("the proposal is already %s", p.Status)
	}
	switch p.Kind {
	case "settings":
		var changes map[string]any
		if err := json.Unmarshal(p.Payload, &changes); err != nil {
			return err
		}
		backup, err := applyConfigChanges(p.Character, changes)
		if err != nil {
			return err
		}
		p.Backup, _ = json.Marshal(backup)
	case "pickit":
		var body struct {
			Line string `json:"line"`
		}
		if err := json.Unmarshal(p.Payload, &body); err != nil {
			return err
		}
		if err := appendAIPickitLine(p.Character, body.Line); err != nil {
			return err
		}
	case "test_run":
		var body struct {
			Runs []string `json:"runs"`
		}
		if err := json.Unmarshal(p.Payload, &body); err != nil {
			return err
		}
		bot.SetNextRuns(p.Character, body.Runs)
	case "new_character":
		var body struct {
			Name  string `json:"name"`
			Class string `json:"class"`
		}
		if err := json.Unmarshal(p.Payload, &body); err != nil {
			return err
		}
		if err := config.CreateFromTemplate(body.Name); err != nil {
			return err
		}
		if err := config.Load(); err != nil {
			return err
		}
		if _, err := applyConfigChanges(body.Name, map[string]any{"character.class": body.Class}); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown proposal kind %q", p.Kind)
	}
	p.Status = "accepted"
	return nil
}

func (s *HttpServer) revertProposal(p *ai.Proposal) error {
	if p.Status != "accepted" {
		return fmt.Errorf("only an accepted proposal can be reverted")
	}
	switch p.Kind {
	case "settings":
		var backup map[string]any
		if err := json.Unmarshal(p.Backup, &backup); err != nil {
			return err
		}
		if _, err := applyConfigChanges(p.Character, backup); err != nil {
			return err
		}
	case "pickit":
		var body struct {
			Line string `json:"line"`
		}
		_ = json.Unmarshal(p.Payload, &body)
		if err := removeAIPickitLine(p.Character, body.Line); err != nil {
			return err
		}
	case "test_run":
		bot.SetNextRuns(p.Character, nil)
	default:
		return fmt.Errorf("a %s proposal cannot be reverted", p.Kind)
	}
	p.Status = "reverted"
	return nil
}

// applyConfigChanges sets dotted yaml paths (e.g. "health.chickenAt") on a
// character config and saves it, returning the previous values.
func applyConfigChanges(character string, changes map[string]any) (map[string]any, error) {
	cfg, ok := config.GetCharacter(character)
	if !ok {
		return nil, fmt.Errorf("unknown character %q", character)
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	backup := map[string]any{}
	for path, val := range changes {
		keys := strings.Split(path, ".")
		node := doc
		for _, k := range keys[:len(keys)-1] {
			next, ok := node[k].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("unknown setting %q", path)
			}
			node = next
		}
		last := keys[len(keys)-1]
		if _, ok := node[last]; !ok {
			return nil, fmt.Errorf("unknown setting %q", path)
		}
		backup[path] = node[last]
		node[last] = val
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	updated := *cfg
	if err := yaml.Unmarshal(out, &updated); err != nil {
		return nil, fmt.Errorf("invalid value: %w", err)
	}
	if err := config.SaveSupervisorConfig(character, &updated); err != nil {
		return nil, err
	}
	return backup, nil
}

func aiPickitFile(character string) string {
	return filepath.Join("config", character, "pickit", "lilith_ai.nip")
}

func appendAIPickitLine(character, line string) error {
	if strings.TrimSpace(line) == "" {
		return fmt.Errorf("empty pickit rule")
	}
	f, err := os.OpenFile(aiPickitFile(character), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(strings.TrimSpace(line) + "\n")
	return err
}

func removeAIPickitLine(character, line string) error {
	b, err := os.ReadFile(aiPickitFile(character))
	if err != nil {
		return err
	}
	var kept []string
	removed := false
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if !removed && strings.TrimSpace(l) == strings.TrimSpace(line) {
			removed = true
			continue
		}
		kept = append(kept, l)
	}
	return os.WriteFile(aiPickitFile(character), []byte(strings.Join(kept, "\n")+"\n"), 0o644)
}

// ---------- tools ----------

func tool(name, desc string, props map[string]any, required ...string) ai.Tool {
	if props == nil {
		props = map[string]any{}
	}
	params := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		params["required"] = required
	}
	return ai.Tool{Type: "function", Function: ai.ToolFunction{Name: name, Description: desc, Parameters: params}}
}

var (
	strProp = func(d string) map[string]any { return map[string]any{"type": "string", "description": d} }
	charArg = map[string]any{"character": strProp("Character (supervisor) name; defaults to the one the player is viewing")}
)

func aiTools() []ai.Tool {
	return []ai.Tool{
		tool("get_bot_state", "Running state of every character: status, current activity, area.", nil),
		tool("get_character_list", "Configured characters with class and run list.", nil),
		tool("get_character_status", "Live stats of a character: level, life, mana, resists, MF/GF, gold.", charArg),
		tool("get_character_gear", "Equipped items, inventory and stash from the latest armory snapshot.", charArg),
		tool("get_run_history", "Recent runs with result, duration, items and XP gained.", map[string]any{"character": charArg["character"], "limit": map[string]any{"type": "integer"}}),
		tool("get_run_statistics", "Aggregated run statistics per route (success rate, chickens, deaths, durations).", charArg),
		tool("get_drop_history", "Items found in the last hours with their outcome (picked up, kept, sold, ...).", map[string]any{"hours": map[string]any{"type": "integer"}}),
		tool("get_recent_log_errors", "Recent warnings and errors from the bot log.", nil),
		tool("get_game_windows", "Running game windows (PIDs) and which character uses each.", nil),
		tool("search_knowledge", "Search the Diablo II knowledge base (runewords, items, areas, mechanics).", map[string]any{"query": strProp("Search terms")}, "query"),
		tool("lookup_runeword", "Recipe of a runeword: runes in order and allowed bases.", map[string]any{"name": strProp("Runeword name")}, "name"),
		tool("get_settings_and_routes", "A character's settings (health, runs, game, character) as YAML.", charArg),
		tool("get_action_journal", "What the assistant did recently.", nil),
		tool("run_bot_command", "Start, stop or pause a character's bot.", map[string]any{"character": charArg["character"],
			"command": map[string]any{"type": "string", "enum": []string{"start", "stop", "pause"}}}, "command"),
		tool("propose_settings", "Propose setting changes; the player must accept them. changes maps dotted yaml paths (e.g. health.chickenAt) to new values.",
			map[string]any{"character": charArg["character"], "summary": strProp("What and why"), "changes": map[string]any{"type": "object"}}, "summary", "changes"),
		tool("propose_pickit", "Propose a NIP pickit rule to add; the player must accept it.",
			map[string]any{"character": charArg["character"], "summary": strProp("Why"), "line": strProp("NIP rule line")}, "summary", "line"),
		tool("propose_new_character", "Propose creating a character profile; the player must accept it.",
			map[string]any{"name": strProp("Profile name"), "class": strProp("Build/class id"), "summary": strProp("Why")}, "name", "class"),
		tool("propose_test_run", "Propose runs for the character's next game; the player must accept them.",
			map[string]any{"character": charArg["character"], "summary": strProp("Why"), "runs": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "runs"),
	}
}

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "error: " + err.Error()
	}
	return string(b)
}

func (s *HttpServer) executeAITool(ctx context.Context, viewing, name string, args map[string]any) (string, error) {
	str := func(k string) string { v, _ := args[k].(string); return v }
	character := str("character")
	if character == "" {
		character = viewing
	}
	switch name {
	case "get_bot_state":
		out := map[string]any{}
		for _, n := range config.OrderedSupervisors() {
			st := s.manager.Status(n)
			out[n] = map[string]any{"status": st.SupervisorStatus, "details": st.Details, "area": st.UI.Area, "level": st.UI.Level}
		}
		return jsonString(out), nil
	case "get_character_list":
		var out []map[string]any
		for _, n := range config.OrderedSupervisors() {
			if cfg, ok := config.GetCharacter(n); ok {
				out = append(out, map[string]any{"name": n, "class": cfg.Character.Class, "runs": cfg.Game.Runs, "difficulty": cfg.Game.Difficulty})
			}
		}
		return jsonString(out), nil
	case "get_character_status":
		return jsonString(s.manager.Status(character).UI), nil
	case "get_character_gear":
		a, err := bot.LoadArmoryData(character)
		if err != nil {
			return "", fmt.Errorf("no armory snapshot for %s yet", character)
		}
		return jsonString(a), nil
	case "get_run_history":
		limit := 20
		if v, ok := args["limit"].(float64); ok && v > 0 {
			limit = int(v)
		}
		res, err := history.Default().Query(history.Filter{Character: character, Limit: limit})
		if err != nil {
			return "", err
		}
		return jsonString(res.Records), nil
	case "get_run_statistics":
		res, err := history.Default().Query(history.Filter{Character: character, Limit: 1})
		if err != nil {
			return "", err
		}
		return jsonString(res.Aggregates), nil
	case "get_drop_history":
		hours := 24.0
		if v, ok := args["hours"].(float64); ok && v > 0 {
			hours = v
		}
		recs, _ := droplog.ReadAll(s.dropLogDir())
		since := time.Now().Add(-time.Duration(hours * float64(time.Hour)))
		var out []map[string]any
		for _, rec := range recs {
			if rec.Time.Before(since) || rec.Outcome == "missed" {
				continue
			}
			out = append(out, map[string]any{"time": rec.Time, "character": rec.Supervisor, "item": rec.Drop.Item.IdentifiedName + " " + string(rec.Drop.Item.Name),
				"quality": rec.Drop.Item.Quality.ToString(), "outcome": rec.Outcome, "reason": rec.Reason})
		}
		if len(out) > 150 {
			out = out[len(out)-150:]
		}
		return jsonString(out), nil
	case "get_recent_log_errors":
		return recentLogErrors(40), nil
	case "get_game_windows":
		procs, err := getRunningProcesses(s.logger)
		if err != nil {
			return "", err
		}
		return jsonString(procs), nil
	case "search_knowledge":
		return jsonString(s.kb.Search(str("query"))), nil
	case "lookup_runeword":
		for _, rw := range action.Runewords {
			if strings.EqualFold(string(rw.Name), str("name")) {
				return jsonString(map[string]any{"name": rw.Name, "runes": rw.Runes, "bases": rw.BaseItemTypes}), nil
			}
		}
		return "", fmt.Errorf("unknown runeword %q", str("name"))
	case "get_settings_and_routes":
		cfg, ok := config.GetCharacter(character)
		if !ok {
			return "", fmt.Errorf("unknown character %q", character)
		}
		b, err := yaml.Marshal(map[string]any{"health": cfg.Health, "game": cfg.Game, "character": cfg.Character, "inventory": cfg.Inventory})
		return string(b), err
	case "get_action_journal":
		return jsonString(s.assistant.Journal()), nil
	case "run_bot_command":
		switch str("command") {
		case "start":
			go func() { _ = s.manager.Start(character, false, false) }()
		case "stop":
			s.manager.Stop(character)
		case "pause":
			s.manager.TogglePause(character)
		default:
			return "", fmt.Errorf("unknown command")
		}
		return "ok", nil
	case "propose_settings", "propose_pickit", "propose_new_character", "propose_test_run":
		kind := strings.TrimPrefix(name, "propose_")
		payload := map[string]any{}
		for k, v := range args {
			if k != "summary" && k != "character" {
				payload[k] = v
			}
		}
		var body any = payload
		if kind == "settings" {
			body = args["changes"]
		}
		p, err := s.assistant.Store.NewProposal(kind, character, str("summary"), body)
		if err != nil {
			return "", err
		}
		return jsonString(map[string]string{"proposal_id": p.ID, "status": "pending: the player reviews it in the panel"}), nil
	}
	return "", fmt.Errorf("unknown tool %q", name)
}

// recentLogErrors returns the last WARN/ERROR lines of the newest log file.
func recentLogErrors(n int) string {
	dir := config.Lilith.LogSaveDirectory
	if dir == "" {
		dir = "logs"
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	sort.Strings(files)
	if len(files) == 0 {
		return "no log files"
	}
	b, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, "WARN") || strings.Contains(l, "ERROR") {
			out = append(out, l)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return strings.Join(out, "\n")
}

// HandleAIEvents turns bot events into assistant signals for watched
// characters (run results, deaths, chickens, errors) and kept drops.
func (s *HttpServer) HandleAIEvents(_ context.Context, e event.Event) error {
	switch ev := e.(type) {
	case event.RunFinishedEvent:
		kind := map[event.FinishReason]string{event.FinishedDied: "death", event.FinishedChicken: "chicken", event.FinishedError: "error"}[ev.Reason]
		if kind == "" {
			kind = "run"
		}
		ai.Publish(ev.Supervisor(), kind, fmt.Sprintf("%s: %s finished — %s", ev.Supervisor(), ev.RunName, ev.Reason))
	case event.ItemOutcomeEvent:
		if ev.Outcome == event.ItemKept || ev.Outcome == event.ItemStashedOut {
			ai.Publish(ev.Supervisor(), "drop", fmt.Sprintf("%s kept %s", ev.Supervisor(), ev.Item.Item.Name))
		}
	}
	return nil
}
