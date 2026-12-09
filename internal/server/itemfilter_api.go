package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"d2rm.local/lilith/internal/config"
	"d2rm.local/lilith/internal/itemfilter"

	"gopkg.in/yaml.v3"
)

// itemFilterYamlPath / compiledNipPath locate a character's lilith-style
// item filter and its compiled pickit output.
func itemFilterYamlPath(folder string) string {
	return filepath.Join("config", folder, "itemfilter.yaml")
}
func itemFilterNipPath(folder string) string {
	// zz_ prefix so it sorts last and is easy to identify as generated.
	return filepath.Join("config", folder, "pickit", "zz_itemfilter.nip")
}

// broadGearNips are lilith's broad "keep a whole quality" pickit files that the
// Loot filter replaces. Kept (not archived): misc (gold/potions/keys), unid
// (unidentified pickup, required so gear is grabbed and IDed before the filter
// judges it), ubers (uber keys/organs).
var broadGearNips = []string{
	"unique", "set", "rare", "magic", "crafted", "white", "high-value", "lilith-quick", "reimagined",
}

// archiveBroadPickit moves the broad keep-rule files out of a character's pickit
// folder into a sibling pickit_archived folder (so nip.ReadDir no longer loads
// them). Idempotent; returns the files moved.
func archiveBroadPickit(folder string) []string {
	pickitDir := filepath.Join("config", folder, "pickit")
	archDir := filepath.Join("config", folder, "pickit_archived")
	var moved []string
	for _, n := range broadGearNips {
		src := filepath.Join(pickitDir, n+".nip")
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := os.MkdirAll(archDir, 0o755); err != nil {
			continue
		}
		if err := os.Rename(src, filepath.Join(archDir, n+".nip")); err == nil {
			moved = append(moved, n+".nip")
		}
	}
	return moved
}

// itemFilterAPI: GET returns the character's item-filter YAML; POST
// {supervisor, yaml} validates + compiles it to the character's pickit and
// reloads the rules so it takes effect, returning the compile report.
func (s *HttpServer) itemFilterAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			Supervisor string          `json:"supervisor"`
			Yaml       string          `json:"yaml"`
			Filter     itemfilter.Filter `json:"filter"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Supervisor == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing supervisor"})
			return
		}
		cfg, ok := config.GetCharacter(body.Supervisor)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown supervisor"})
			return
		}

		// The UI sends a structured filter (JSON); raw yaml is also accepted.
		yamlBytes := []byte(body.Yaml)
		if body.Filter != nil {
			b, err := yaml.Marshal(body.Filter)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad filter: " + err.Error()})
				return
			}
			yamlBytes = b
		}

		// Validate + compile first; do not touch files if it is bad.
		nipText, res, err := itemfilter.CompileToNIP(yamlBytes)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid filter: " + err.Error()})
			return
		}

		folder := cfg.ConfigFolderName
		if err := os.WriteFile(itemFilterYamlPath(folder), yamlBytes, 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		nipPath := itemFilterNipPath(folder)
		if err := os.MkdirAll(filepath.Dir(nipPath), 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := os.WriteFile(nipPath, []byte(nipText), 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		rules := 0
		for _, l := range res.Lines {
			if l != "" && l[0] != '/' {
				rules++
			}
		}

		// A non-empty Loot filter is authoritative: archive lilith's broad
		// keep-rules (unique.nip "keep all uniques", etc.) so the filter's
		// selections actually restrict what is kept. misc.nip (gold/potions),
		// unid.nip (unidentified pickup) and ubers.nip stay. Reversible.
		var archived []string
		if rules > 0 {
			archived = archiveBroadPickit(cfg.ConfigFolderName)
		}

		// Reload compiled rules so the change takes effect.
		config.ClearNIPCache()
		if err := config.Load(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "saved but reload failed: " + err.Error()})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"supervisor": body.Supervisor, "rules": rules,
			"warnings": res.Warnings, "todo": res.TODO, "archived": archived,
		})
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
	var yamlText string
	var filter itemfilter.Filter
	if b, err := os.ReadFile(itemFilterYamlPath(cfg.ConfigFolderName)); err == nil {
		yamlText = string(b)
		filter, _ = itemfilter.Parse(b)
	}
	if filter == nil {
		filter = itemfilter.Filter{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"supervisor": sup, "yaml": yamlText, "filter": filter})
}
