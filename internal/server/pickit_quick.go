package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"d2rm.local/lilith/internal/config"
	"github.com/hectorgimenez/d2go/pkg/nip"
)

// Quick setup: a grid of item categories x qualities that writes simple
// pickit rules into a managed file (lilith-quick.nip) in the character's
// pickit folder. The file itself is the saved state: every rule carries a
// "// quick:<category>:<quality>" marker.

const quickPickitFile = "lilith-quick.nip"

type quickCategory struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group"`
	expr  string
}

func typeAny(types ...string) string {
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = "[type] == " + t
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, " || ") + ")"
}

var quickCategories = []quickCategory{
	{"rings", "Rings", "Jewelry", typeAny("ring")},
	{"amulets", "Amulets", "Jewelry", typeAny("amulet")},
	{"jewels", "Jewels", "Jewelry", typeAny("jewel")},
	{"smallcharms", "Small charms", "Charms", "[name] == smallcharm"},
	{"largecharms", "Large charms", "Charms", "[name] == largecharm"},
	{"grandcharms", "Grand charms", "Charms", "[name] == grandcharm"},
	{"helms", "Helms & circlets", "Armor", typeAny("helm", "circlet", "pelt", "primalhelm")},
	{"armor", "Body armor", "Armor", typeAny("armor")},
	{"shields", "Shields", "Armor", typeAny("shield", "auricshields", "voodooheads")},
	{"gloves", "Gloves", "Armor", typeAny("gloves")},
	{"boots", "Boots", "Armor", typeAny("boots")},
	{"belts", "Belts", "Armor", typeAny("belt")},
	{"weapons", "Weapons", "Weapons", typeAny("axe", "sword", "mace", "hammer", "club", "scepter", "wand", "staff",
		"spear", "polearm", "bow", "crossbow", "javelin", "knife", "throwingknife", "throwingaxe", "orb",
		"amazonbow", "amazonspear", "amazonjavelin", "handtohand", "assassinclaw")},
}

var quickQualities = []string{"magic", "rare", "set", "unique"}

var quickMarker = regexp.MustCompile(`//\s*quick:([a-z]+):([a-z]+)`)

// characterPickitDir mirrors config.Load: the centralized folder when the
// character uses it, otherwise config/<character>/pickit.
func characterPickitDir(character string) (string, error) {
	cfg, ok := config.GetCharacter(character)
	if !ok {
		return "", fmt.Errorf("unknown character %q", character)
	}
	if config.Lilith.CentralizedPickitPath != "" && cfg.UseCentralizedPickit {
		if _, err := os.Stat(config.Lilith.CentralizedPickitPath); err == nil {
			return config.Lilith.CentralizedPickitPath, nil
		}
	}
	return filepath.Abs(filepath.Join("config", character, "pickit"))
}

func readQuickSelection(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return []string{}
	}
	defer f.Close()
	sel := []string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "//") {
			continue // commented-out rules are not active
		}
		if m := quickMarker.FindStringSubmatch(line); m != nil {
			sel = append(sel, m[1]+":"+m[2])
		}
	}
	return sel
}

func (s *HttpServer) pickitQuickAPI(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		character := r.URL.Query().Get("character")
		dir, err := characterPickitDir(character)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		otherFiles := []string{}
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".nip") && e.Name() != quickPickitFile {
					otherFiles = append(otherFiles, e.Name())
				}
			}
		}
		sort.Strings(otherFiles)
		writeJSON(w, http.StatusOK, map[string]any{
			"folder":     dir,
			"file":       quickPickitFile,
			"categories": quickCategories,
			"qualities":  quickQualities,
			"selected":   readQuickSelection(filepath.Join(dir, quickPickitFile)),
			"otherFiles": otherFiles,
		})
	case http.MethodPost:
		var body struct {
			Character string   `json:"character"`
			Selected  []string `json:"selected"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
			return
		}
		dir, err := characterPickitDir(body.Character)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		want := map[string]bool{}
		for _, k := range body.Selected {
			want[k] = true
		}
		var b strings.Builder
		b.WriteString("// Lilith quick setup. This file is rewritten by the Pickit editor's\n")
		b.WriteString("// Quick setup tab; edit your own rules in the other .nip files.\n\n")
		n := 0
		for _, c := range quickCategories {
			for _, q := range quickQualities {
				key := c.ID + ":" + q
				if !want[key] {
					continue
				}
				line := fmt.Sprintf("%s && [quality] == %s // quick:%s:%s %s", c.expr, q, c.ID, q, c.Label)
				if _, err := nip.NewRule(line, quickPickitFile, n+4); err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("rule for %s (%s) is invalid: %v", c.Label, q, err)})
					return
				}
				b.WriteString(line + "\n")
				n++
			}
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := os.WriteFile(filepath.Join(dir, quickPickitFile), []byte(b.String()), 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		reloaded := true
		if err := s.manager.ReloadConfig(); err != nil {
			reloaded = false
			s.logger.Warn("Pickit quick setup saved but reload failed", "error", err)
		}
		writeJSON(w, http.StatusOK, map[string]any{"rules": n, "reloaded": reloaded, "path": filepath.Join(dir, quickPickitFile)})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// pickitFolderAPI returns the character's pickit folder so the builder can
// load it without the folder dialog.
func (s *HttpServer) pickitFolderAPI(w http.ResponseWriter, r *http.Request) {
	dir, err := characterPickitDir(r.URL.Query().Get("character"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"folder": dir})
}
