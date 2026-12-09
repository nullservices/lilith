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

// restoreBroadPickit moves the archived broad keep-rule files back into the
// pickit folder (undo of archiveBroadPickit). Idempotent; returns files moved.
func restoreBroadPickit(folder string) []string {
	pickitDir := filepath.Join("config", folder, "pickit")
	archDir := filepath.Join("config", folder, "pickit_archived")
	var moved []string
	for _, n := range broadGearNips {
		src := filepath.Join(archDir, n+".nip")
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := os.Rename(src, filepath.Join(pickitDir, n+".nip")); err == nil {
			moved = append(moved, n+".nip")
		}
	}
	return moved
}

// broadRulesArchived reports whether the broad keep-rules are currently
// archived (i.e. the Loot filter is authoritative for this character).
func broadRulesArchived(folder string) bool {
	archDir := filepath.Join("config", folder, "pickit_archived")
	for _, n := range broadGearNips {
		if _, err := os.Stat(filepath.Join(archDir, n+".nip")); err == nil {
			return true
		}
	}
	return false
}

// itemFilterAPI: GET returns the character's item-filter YAML; POST
// {supervisor, yaml} validates + compiles it to the character's pickit and
// reloads the rules so it takes effect, returning the compile report.
func (s *HttpServer) itemFilterAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			Supervisor    string            `json:"supervisor"`
			Yaml          string            `json:"yaml"`
			Filter        itemfilter.Filter `json:"filter"`
			Authoritative *bool             `json:"authoritative"`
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

		// "Authoritative" (GUI toggle) controls whether the broad keep-rules
		// are archived (filter restricts loot) or restored (filter adds to the
		// broad keeps). Default when the flag is absent: authoritative iff the
		// filter has entries. Fully reversible from the app.
		authoritative := rules > 0
		if body.Authoritative != nil {
			authoritative = *body.Authoritative
		}
		var archived, restored []string
		if authoritative {
			archived = archiveBroadPickit(cfg.ConfigFolderName)
		} else {
			restored = restoreBroadPickit(cfg.ConfigFolderName)
		}

		// Reload compiled rules so the change takes effect.
		config.ClearNIPCache()
		if err := config.Load(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "saved but reload failed: " + err.Error()})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"supervisor": body.Supervisor, "rules": rules,
			"warnings": res.Warnings, "todo": res.TODO,
			"archived": archived, "restored": restored,
			"authoritative": broadRulesArchived(cfg.ConfigFolderName),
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
	b, err := os.ReadFile(itemFilterYamlPath(cfg.ConfigFolderName))
	usingDefault := false
	if err != nil {
		// No per-character filter yet: fall back to the bundled lilith
		// default so every character starts from the full curated filter.
		if db, derr := os.ReadFile(filepath.Join("config", "loot-default.yaml")); derr == nil {
			b = db
			usingDefault = true
		}
	}
	if b != nil {
		yamlText = string(b)
		filter, _ = itemfilter.Parse(b)
	}
	if filter == nil {
		filter = itemfilter.Filter{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"supervisor": sup, "yaml": yamlText, "filter": filter,
		"authoritative": broadRulesArchived(cfg.ConfigFolderName),
		"usingDefault":  usingDefault,
	})
}
