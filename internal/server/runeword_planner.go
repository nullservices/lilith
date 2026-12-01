package server

import (
	"net/http"
	"sort"
	"strings"

	"d2rm.local/lilith/internal/action"
	"d2rm.local/lilith/internal/bot"
	"d2rm.local/lilith/internal/config"
)

// The runeword planner counts the runes every character holds (from the
// armory snapshots) and lists which runewords those runes can already make.

type plannerRecipe struct {
	Name     string   `json:"name"`
	Runes    []string `json:"runes"`
	Missing  []string `json:"missing"`
	Makeable bool     `json:"makeable"`
	Bases    []string `json:"bases"`
}

func runeCount(items []bot.ArmoryItem, counts map[string]int) {
	for _, it := range items {
		if !strings.HasSuffix(it.Name, "Rune") {
			continue
		}
		qty := 1
		for _, st := range it.Stats {
			if st.ID == 70 && st.Value > 0 { // stacked runes (runes tab)
				qty = st.Value
			}
		}
		counts[it.Name] += qty
	}
}

func (s *HttpServer) runewordPlannerAPI(w http.ResponseWriter, _ *http.Request) {
	counts := map[string]int{}
	for _, name := range config.OrderedSupervisors() {
		a, err := bot.LoadArmoryData(name)
		if err != nil {
			continue
		}
		for _, group := range [][]bot.ArmoryItem{a.Inventory, a.Stash, a.SharedStash1, a.SharedStash2, a.SharedStash3,
			a.SharedStash4, a.SharedStash5, a.SharedStash6, a.RunesTab, a.Cube} {
			runeCount(group, counts)
		}
	}
	recipes := make([]plannerRecipe, 0, len(action.Runewords))
	for _, rw := range action.Runewords {
		need := map[string]int{}
		for _, r := range rw.Runes {
			need[r]++
		}
		var missing []string
		for r, n := range need {
			for i := counts[r]; i < n; i++ {
				missing = append(missing, r)
			}
		}
		sort.Strings(missing)
		recipes = append(recipes, plannerRecipe{Name: string(rw.Name), Runes: rw.Runes, Missing: missing,
			Makeable: len(missing) == 0, Bases: rw.BaseItemTypes})
	}
	sort.SliceStable(recipes, func(i, j int) bool {
		if recipes[i].Makeable != recipes[j].Makeable {
			return recipes[i].Makeable
		}
		return len(recipes[i].Missing) < len(recipes[j].Missing)
	})
	writeJSON(w, http.StatusOK, map[string]any{"runes": counts, "recipes": recipes})
}

// runewordsLanding is the Runeword maker entry page: pick a character for
// crafting, or use the planner across all characters.
func (s *HttpServer) runewordsLanding(w http.ResponseWriter) {
	if err := s.templates.ExecuteTemplate(w, "runewords_landing.gohtml", map[string]any{"Supervisors": config.OrderedSupervisors()}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
