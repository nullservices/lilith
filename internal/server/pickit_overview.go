package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/hectorgimenez/d2go/pkg/data"
	"github.com/hectorgimenez/d2go/pkg/data/item"
	"github.com/hectorgimenez/d2go/pkg/nip"

	"d2rm.local/lilith/internal/config"
)

// "What gets picked up": a plain-language overview of a character's pickit.
// Rules are grouped by category, every rule gets a readable description and
// a keep condition, and a checklist of sample valuables shows coverage.

type overviewRule struct {
	File          string `json:"file"`
	Line          int    `json:"line"`
	Raw           string `json:"raw"`
	Explain       string `json:"explain"`
	KeepCondition string `json:"keepCondition"` // always / after_identify / max_quantity
	Origin        string `json:"origin"`        // mine / assistant / preset
	Editable      bool   `json:"editable"`
}

type overviewCategory struct {
	ID      string         `json:"id"`
	Label   string         `json:"label"`
	Rules   []overviewRule `json:"rules"`
	Covered int            `json:"covered"`
	Total   int            `json:"total"`
	State   string         `json:"state"` // covered / conditional / uncovered
	Summary string         `json:"summary"`
}

type checklistItem struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Category string `json:"category"`
	Base     string `json:"base"`
	Quality  int    `json:"quality"`
	Covered  bool   `json:"covered"`
	Keep     string `json:"keep"` // keep / after_identify / none
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
}

var overviewCategories = []struct{ id, label string }{
	{"runes", "Runes"}, {"uniques", "Unique items"}, {"sets", "Set items"}, {"charms", "Charms"},
	{"jewels", "Jewels"}, {"gems", "Gems"}, {"keys_essences", "Keys and essences"},
	{"runeword_bases", "Runeword bases"}, {"rare_magic", "Rare and magic"},
	{"gold_consumables", "Gold and consumables"}, {"other", "Other"},
}

// Sample valuables used to measure coverage (named uniques/sets are checked
// as unidentified bases of that quality).
var overviewSamples = []checklistItem{
	{ID: "ber", Label: "Ber Rune", Category: "runes", Base: "BerRune", Quality: int(item.QualityNormal)},
	{ID: "jah", Label: "Jah Rune", Category: "runes", Base: "JahRune", Quality: int(item.QualityNormal)},
	{ID: "sur", Label: "Sur Rune", Category: "runes", Base: "SurRune", Quality: int(item.QualityNormal)},
	{ID: "lo", Label: "Lo Rune", Category: "runes", Base: "LoRune", Quality: int(item.QualityNormal)},
	{ID: "ohm", Label: "Ohm Rune", Category: "runes", Base: "OhmRune", Quality: int(item.QualityNormal)},
	{ID: "vex", Label: "Vex Rune", Category: "runes", Base: "VexRune", Quality: int(item.QualityNormal)},
	{ID: "ist", Label: "Ist Rune", Category: "runes", Base: "IstRune", Quality: int(item.QualityNormal)},
	{ID: "shako", Label: "Unique Shako (Harlequin Crest)", Category: "uniques", Base: "Shako", Quality: int(item.QualityUnique)},
	{ID: "unique_ring", Label: "Unique ring", Category: "uniques", Base: "Ring", Quality: int(item.QualityUnique)},
	{ID: "unique_amulet", Label: "Unique amulet", Category: "uniques", Base: "Amulet", Quality: int(item.QualityUnique)},
	{ID: "set_amulet", Label: "Set amulet", Category: "sets", Base: "Amulet", Quality: int(item.QualitySet)},
	{ID: "annihilus", Label: "Unique small charm (Annihilus)", Category: "charms", Base: "SmallCharm", Quality: int(item.QualityUnique)},
	{ID: "torch", Label: "Unique large charm (Torch)", Category: "charms", Base: "LargeCharm", Quality: int(item.QualityUnique)},
	{ID: "gheed", Label: "Unique grand charm (Gheed's)", Category: "charms", Base: "GrandCharm", Quality: int(item.QualityUnique)},
	{ID: "rare_jewel", Label: "Rare jewel", Category: "jewels", Base: "Jewel", Quality: int(item.QualityRare)},
	{ID: "perfect_amethyst", Label: "Perfect Amethyst", Category: "gems", Base: "PerfectAmethyst", Quality: int(item.QualityNormal)},
	{ID: "perfect_skull", Label: "Perfect Skull", Category: "gems", Base: "PerfectSkull", Quality: int(item.QualityNormal)},
	{ID: "key_terror", Label: "Key of Terror", Category: "keys_essences", Base: "KeyOfTerror", Quality: int(item.QualityNormal)},
	{ID: "key_hate", Label: "Key of Hate", Category: "keys_essences", Base: "KeyOfHate", Quality: int(item.QualityNormal)},
	{ID: "key_destruction", Label: "Key of Destruction", Category: "keys_essences", Base: "KeyOfDestruction", Quality: int(item.QualityNormal)},
	{ID: "monarch", Label: "Monarch (Spirit base)", Category: "runeword_bases", Base: "Monarch", Quality: int(item.QualityNormal)},
	{ID: "archon_plate", Label: "Archon Plate (Enigma base)", Category: "runeword_bases", Base: "ArchonPlate", Quality: int(item.QualitySuperior)},
	{ID: "rare_ring", Label: "Rare ring", Category: "rare_magic", Base: "Ring", Quality: int(item.QualityRare)},
	{ID: "rare_diadem", Label: "Rare diadem", Category: "rare_magic", Base: "Diadem", Quality: int(item.QualityRare)},
}

var (
	reCond     = regexp.MustCompile(`\[([a-z0-9]+)\]\s*(==|!=|>=|<=|>|<)\s*([a-z0-9_.]+)`)
	opWords    = map[string]string{"==": "is", "!=": "is not", ">=": "at least", "<=": "at most", ">": "greater than", "<": "less than"}
	propWords  = map[string]string{"name": "item", "type": "type", "quality": "quality", "flag": "flag", "sockets": "sockets", "maxquantity": "maximum quantity", "tier": "equipment tier", "merctier": "mercenary equipment tier"}
	gemWords   = []string{"chipped", "flawed", "flawless", "perfect", "gem", "skull", "amethyst", "topaz", "sapphire", "emerald", "ruby", "diamond"}
	charmWords = []string{"smallcharm", "largecharm", "grandcharm", "charm"}
)

// explainSection turns one NIP section into plain words.
func explainSection(section string) string {
	section = strings.TrimSpace(section)
	if section == "" {
		return ""
	}
	parts := []string{}
	for _, m := range reCond.FindAllStringSubmatch(strings.ToLower(section), -1) {
		prop := propWords[m[1]]
		if prop == "" {
			prop = m[1]
		}
		parts = append(parts, prop+" "+opWords[m[2]]+" "+strings.ReplaceAll(m[3], "_", " "))
	}
	if len(parts) == 0 {
		return section
	}
	joiner := " and "
	if strings.Contains(section, "||") && !strings.Contains(section, "&&") {
		joiner = " or "
	}
	return strings.Join(parts, joiner)
}

func splitNIP(raw string) (string, string, string) {
	line := raw
	if i := strings.Index(line, "//"); i >= 0 {
		line = line[:i]
	}
	parts := strings.SplitN(line, "#", 3)
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	return parts[0], parts[1], parts[2]
}

func classifyRule(raw string) string {
	l := strings.ToLower(raw)
	has := func(s string) bool { return strings.Contains(l, s) }
	stage1, _, _ := splitNIP(l)
	switch {
	case regexp.MustCompile(`\[name\]\s*==\s*[a-z]+rune\b`).MatchString(stage1) || has("[type] == rune"):
		return "runes"
	case has("gold") || has("potion") || has("scroll") || has("tome") || has("[type] == healingpotion"):
		return "gold_consumables"
	case containsAny(stage1, charmWords):
		return "charms"
	case has("jewel"):
		return "jewels"
	case has("key") || has("essence") || has("token"):
		return "keys_essences"
	case containsAny(stage1, gemWords):
		return "gems"
	case has("[quality] == unique"):
		return "uniques"
	case has("[quality] == set"):
		return "sets"
	case has("[sockets]") && (has("[quality] <= superior") || has("[quality] == normal") || has("[quality] == superior")):
		return "runeword_bases"
	case has("[quality] == rare") || has("[quality] == magic") || has("[quality] >= magic"):
		return "rare_magic"
	}
	return "other"
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func ruleOrigin(file string) string {
	switch strings.ToLower(filepath.Base(file)) {
	case "my_rules.nip":
		return "mine"
	case "lilith_ai.nip":
		return "assistant"
	}
	return "preset"
}

func keepCondition(raw string) string {
	_, stage2, rest := splitNIP(raw)
	switch {
	case strings.TrimSpace(stage2) != "":
		return "after_identify"
	case strings.Contains(strings.ToLower(rest), "maxquantity"):
		return "max_quantity"
	}
	return "always"
}

func evalSample(rules nip.Rules, s checklistItem) checklistItem {
	it := data.Item{ID: item.GetIDByName(s.Base), Name: item.Name(s.Base), Quality: item.Quality(s.Quality), Identified: false}
	rule, res := rules.EvaluateAll(it)
	switch res {
	case nip.RuleResultFullMatch:
		s.Covered, s.Keep = true, "keep"
	case nip.RuleResultPartial:
		s.Covered, s.Keep = true, "after_identify"
	default:
		s.Keep = "none"
	}
	if s.Covered {
		s.File, s.Line = filepath.Base(rule.Filename), rule.LineNumber
	}
	return s
}

func (s *HttpServer) pickitOverviewAPI(w http.ResponseWriter, r *http.Request) {
	cfg, ok := config.GetCharacter(r.URL.Query().Get("character"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Choose a character to see its rules."})
		return
	}
	rules := cfg.Runtime.Rules
	cats := map[string]*overviewCategory{}
	order := []*overviewCategory{}
	for _, c := range overviewCategories {
		oc := &overviewCategory{ID: c.id, Label: c.label, Rules: []overviewRule{}}
		cats[c.id] = oc
		order = append(order, oc)
	}
	for _, rule := range rules {
		stage1, stage2, _ := splitNIP(rule.RawLine)
		explain := explainSection(stage1)
		if e2 := explainSection(stage2); e2 != "" {
			explain += "; kept if " + e2
		}
		file := filepath.Base(rule.Filename)
		cats[classifyRule(rule.RawLine)].Rules = append(cats[classifyRule(rule.RawLine)].Rules, overviewRule{
			File: file, Line: rule.LineNumber, Raw: strings.TrimSpace(rule.RawLine), Explain: explain,
			KeepCondition: keepCondition(rule.RawLine), Origin: ruleOrigin(file), Editable: true,
		})
	}
	checklist := make([]checklistItem, 0, len(overviewSamples))
	coveredTotal := 0
	for _, sample := range overviewSamples {
		res := evalSample(rules, sample)
		checklist = append(checklist, res)
		c := cats[res.Category]
		c.Total++
		if res.Covered {
			c.Covered++
			coveredTotal++
		}
	}
	for _, c := range order {
		switch {
		case c.Total == 0 && len(c.Rules) == 0:
			c.State, c.Summary = "uncovered", "not picked up"
		case c.Total == 0:
			c.State, c.Summary = "conditional", "coverage is unknown"
		case c.Covered == 0:
			c.State, c.Summary = "uncovered", "not picked up"
		case c.Covered == c.Total:
			c.State, c.Summary = "covered", "all examples covered"
		default:
			c.State, c.Summary = "conditional", "covered examples: "+itoa(c.Covered)+" of "+itoa(c.Total)
		}
		sort.SliceStable(c.Rules, func(i, j int) bool { return c.Rules[i].File < c.Rules[j].File })
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"character": cfg.ConfigFolderName, "ruleCount": len(rules), "categories": order,
		"checklist": map[string]any{"items": checklist, "covered": coveredTotal, "total": len(checklist)},
	})
}

// pickitCheckAPI answers "Will the bot pick up…" for one base and quality.
func (s *HttpServer) pickitCheckAPI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Character string `json:"character"`
		Base      string `json:"base"`
		Quality   string `json:"quality"`
		Ethereal  bool   `json:"ethereal"`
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
	q := map[string]item.Quality{"lowquality": item.QualityLowQuality, "normal": item.QualityNormal, "superior": item.QualitySuperior,
		"magic": item.QualityMagic, "set": item.QualitySet, "rare": item.QualityRare, "unique": item.QualityUnique, "crafted": item.QualityCrafted}[strings.ToLower(body.Quality)]
	if q == 0 {
		q = item.QualityNormal
	}
	it := data.Item{ID: item.GetIDByName(body.Base), Name: item.Name(body.Base), Quality: q, Ethereal: body.Ethereal}
	rule, res := cfg.Runtime.Rules.EvaluateAll(it)
	out := map[string]any{"pickUp": res != nip.RuleResultNoMatch}
	switch res {
	case nip.RuleResultFullMatch:
		out["keep"], out["verdict"] = "keep", "Will pick up and keep"
	case nip.RuleResultPartial:
		out["keep"], out["verdict"] = "after_identify", "Will pick up, keep conditionally"
	default:
		out["keep"], out["verdict"], out["reason"] = "none", "Will not pick up", "No rule matches."
	}
	if res != nip.RuleResultNoMatch {
		stage1, stage2, _ := splitNIP(rule.RawLine)
		out["ruleFile"], out["ruleLine"] = filepath.Base(rule.Filename), rule.LineNumber
		out["explain"] = explainSection(stage1)
		if e2 := explainSection(stage2); e2 != "" {
			out["keepIf"] = e2
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
