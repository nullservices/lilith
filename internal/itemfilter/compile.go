// Package itemfilter implements the item-filter model and compiles
// it to lilith NIP rules. The filter is the lilith per-category drill-down
// (runes / gems / uniques / sets / rares / magic / bases), where each entry
// picks items by name or base code with optional stat thresholds and compound
// conditions (at_least N of M, any_of, all_of). NIP is compiled by expr-lang,
// which supports arithmetic and ternaries, so the compound logic maps exactly:
//
//	leaf  {item_fastercastrate: {min: 10}}   -> [itemfastercastrate] >= 10
//	sum   {a+b: {min}}                       -> ([a]+[b]) >= min
//	any_of [A,B]                             -> (A || B)
//	all_of [A,B]                             -> (A && B)
//	at_least {count:N, of:[A,B,C]}           -> ((A?1:0)+(B?1:0)+(C?1:0)) >= N
//
// Compiling to NIP keeps lilith's proven keep/skip engine (used across pickup,
// cube, gamble, identify, stash) unchanged while giving the exact
// filter content and menu.
package itemfilter

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hectorgimenez/d2go/pkg/data/item"
	"github.com/hectorgimenez/d2go/pkg/nip"
	"gopkg.in/yaml.v3"
)

// Filter is category -> list of entries, each a raw lilith entry.
type Filter map[string][]map[string]any

var nonAlnum = regexp.MustCompile(`[^a-z0-9]`)

func nipName(s string) string { return nonAlnum.ReplaceAllString(strings.ToLower(s), "") }

var metaKeys = map[string]bool{
	"name": true, "codes": true, "quality": true, "min_tier": true,
	"max_tier": true, "silent": true, "notify": true, "ethereal": true,
	"types": true, "tier": true, "unidentified": true,
}

// tierAlias maps a lilith tier name to the NIP [class] value.
var tierAlias = map[string]string{
	"normal": "normal", "exceptional": "exceptional", "elite": "elite",
}

// singleSkillByID / nonClassSkillByID map a D2 skill id to its NIP alias
// (built from the nip stat-alias table, where single-skill aliases are
// {107, skillID} and non-class-skill aliases are {97, skillID}).
var singleSkillByID = skillReverse(107)
var nonClassSkillByID = skillReverse(97)

func skillReverse(statID int) map[int]string {
	m := map[int]string{}
	for name, v := range nip.StatAliases {
		if len(v) >= 2 && v[0] == statID {
			if _, ok := m[v[1]]; !ok {
				m[v[1]] = name
			}
		}
	}
	return m
}

// skillExpr handles item_singleskill / item_nonclassskill, which are either a
// single {skill: id, level: {min}} map or a list of them (any-of).
func skillExpr(val any, byID map[int]string, warn *[]string) (string, error) {
	entries := []any{val}
	if lst, ok := val.([]any); ok {
		entries = lst
	}
	var subs []string
	for _, e := range entries {
		m, ok := asMap(e)
		if !ok {
			return "", unmapped{"skill node"}
		}
		id, _ := num(m["skill"])
		name := byID[id]
		if name == "" {
			*warn = append(*warn, fmt.Sprintf("skillid:%d", id))
			return "", unmapped{fmt.Sprintf("skill id %d", id)}
		}
		lvl := 1
		if l, ok := minOf(m["level"]); ok {
			lvl = l
		}
		subs = append(subs, fmt.Sprintf("[%s] >= %d", name, lvl))
	}
	if len(subs) == 0 {
		return "", unmapped{"empty skill node"}
	}
	if len(subs) == 1 {
		return subs[0], nil
	}
	return "(" + strings.Join(subs, " || ") + ")", nil
}

// tierValues returns the NIP [class] values for a tier: entry (scalar or list).
func tierValues(v any) []string {
	var out []string
	add := func(s string) {
		if a, ok := tierAlias[strings.ToLower(s)]; ok {
			out = append(out, a)
		}
	}
	switch t := v.(type) {
	case string:
		add(t)
	case []any:
		for _, e := range t {
			if s, ok := e.(string); ok {
				add(s)
			}
		}
	}
	return out
}

// baseSelectors returns the item-matching prefixes for an entry: base names
// from codes, item types from types, or (when neither is present, e.g. a
// menu-built rule) the entry name. Name is treated as a label whenever
// codes/types are given.
func baseSelectors(e map[string]any, warn *[]string) []string {
	var out []string
	codes, _ := e["codes"].([]any)
	types, _ := e["types"].([]any)
	for _, c := range codes {
		cs, _ := c.(string)
		if bn := codeToName[cs]; bn != "" {
			out = append(out, "[name] == "+bn)
		} else {
			*warn = append(*warn, "basecode:"+cs)
		}
	}
	for _, t := range types {
		if ts, ok := t.(string); ok {
			out = append(out, "[type] == "+nipName(ts))
		}
	}
	if len(out) == 0 {
		if name, _ := e["name"].(string); name != "" {
			out = append(out, "[name] == "+nipName(name))
		}
	}
	return out
}

// entrySelectors expands an entry into one or more NIP stage-1 selectors,
// combining the base match with quality, ethereal flag and tier/class.
func entrySelectors(q string, e map[string]any, warn *[]string) []string {
	bases := baseSelectors(e, warn)
	suf := ""
	if q != "" {
		suf += " && [quality] == " + q
	}
	if eth, ok := e["ethereal"].(bool); ok {
		if eth {
			suf += " && [flag] == ethereal"
		} else {
			suf += " && [flag] != ethereal"
		}
	}
	tiers := tierValues(e["tier"])
	var out []string
	for _, b := range bases {
		s := b + suf
		if len(tiers) == 0 {
			out = append(out, s)
			continue
		}
		for _, t := range tiers {
			out = append(out, s+" && [class] == "+t)
		}
	}
	return out
}

var statSpecial = map[string]string{"all_resist": "allres"}

var runes = []string{"el", "eld", "tir", "nef", "eth", "ith", "tal", "ral", "ort", "thul",
	"amn", "sol", "shael", "dol", "hel", "io", "lum", "ko", "fal", "lem",
	"pul", "um", "mal", "ist", "gul", "vex", "ohm", "lo", "sur", "ber",
	"jah", "cham", "zod"}

var tabAlias = map[int]string{
	0: "itemaddbowandcrossbowskilltab", 1: "itemaddpassiveandmagicskilltab",
	2: "itemaddjavelinandspearskilltab", 3: "itemaddfireskilltab",
	4: "itemaddlightningskilltab", 5: "itemaddcoldskilltab",
	6: "itemaddcursesskilltab", 7: "itemaddpoisonandboneskilltab",
	8: "itemaddnecromancersummoningskilltab", 9: "itemaddpaladincombatskilltab",
	10: "itemaddoffensiveaurasskilltab", 11: "itemadddefensiveaurasskilltab",
	12: "itemaddbarbariancombatskilltab", 13: "itemaddmasteriesskilltab",
	14: "itemaddwarcriesskilltab", 15: "itemaddsummoningskilltab",
	16: "itemaddshapeshiftingskilltab", 17: "itemaddelementalskilltab",
	18: "itemaddtrapsskilltab", 19: "itemaddshadowdisciplinesskilltab",
	20: "itemaddmartialartsskilltab", 21: "itemaddeldritchskilltab",
	22: "itemaddchaosskilltab", 23: "itemadddemonskilltab",
}

var classSkill = map[int]string{
	0: "itemaddamazonskills", 1: "itemaddsorceressskills", 2: "itemaddnecromancerskills",
	3: "itemaddpaladinskills", 4: "itemaddbarbarianskills", 5: "itemadddruidskills",
	6: "itemaddassassinskills", 7: "itemaddwarlockskills",
}

var quality = map[string]string{"uniques": "unique", "sets": "set"}
var typeQuality = map[string]string{"rares": "rare", "magic": "magic", "bases": "normal"}

// codeToName maps every base-item code to its normalized base name.
var codeToName = func() map[string]string {
	m := map[string]string{}
	for _, d := range item.Desc {
		n := nipName(d.Name)
		for _, c := range []string{d.Code, d.NormalCode, d.UberCode, d.UltraCode} {
			if c != "" {
				if _, ok := m[c]; !ok {
					m[c] = n
				}
			}
		}
	}
	return m
}()

func validAlias(a string) bool { _, ok := nip.StatAliases[a]; return ok }

func mapStat(key string) (string, bool) {
	if s, ok := statSpecial[key]; ok {
		return s, validAlias(s)
	}
	a := strings.ReplaceAll(key, "_", "")
	return a, validAlias(a)
}

// Result of a compile.
type Result struct {
	Lines    []string
	Warnings []string
	TODO     map[string]int
}

type unmapped struct{ what string }

func (u unmapped) Error() string { return u.what }

func num(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

// minOf returns the min threshold from a {min: N} (or {level:{min:N}}) node.
func minOf(v any) (int, bool) {
	if m, ok := asMap(v); ok {
		if mv, ok := m["min"]; ok {
			return num(mv)
		}
	}
	return num(v)
}

func leaf(key string, minVal int, warn *[]string) (string, error) {
	if strings.Contains(key, "+") {
		var parts []string
		for _, k := range strings.Split(key, "+") {
			a, ok := mapStat(k)
			if !ok {
				*warn = append(*warn, key)
				return "", unmapped{key}
			}
			parts = append(parts, "["+a+"]")
		}
		return "(" + strings.Join(parts, " + ") + fmt.Sprintf(") >= %d", minVal), nil
	}
	a, ok := mapStat(key)
	if !ok {
		*warn = append(*warn, key)
		return "", unmapped{key}
	}
	return fmt.Sprintf("[%s] >= %d", a, minVal), nil
}

// nodeExpr turns a filter node into an expr-lang boolean, or unmapped error.
func nodeExpr(node map[string]any, warn *[]string) (string, error) {
	var terms []string
	add := func(s string) {
		if s != "" {
			terms = append(terms, s)
		}
	}
	for key, val := range node {
		if metaKeys[key] {
			continue
		}
		switch key {
		case "item_numsockets":
			add(socketExpr(val))
		case "any_of", "all_of":
			subs, err := subExprs(val, warn)
			if err != nil {
				return "", err
			}
			op := " || "
			if key == "all_of" {
				op = " && "
			}
			terms = append(terms, "("+strings.Join(subs, op)+")")
		case "at_least":
			m, ok := asMap(val)
			if !ok {
				return "", unmapped{key}
			}
			n, _ := num(m["count"])
			subs, err := subExprs(m["of"], warn)
			if err != nil {
				return "", err
			}
			var sum []string
			for _, s := range subs {
				sum = append(sum, "("+s+" ? 1 : 0)")
			}
			terms = append(terms, fmt.Sprintf("((%s) >= %d)", strings.Join(sum, " + "), n))
		case "item_addclassskills":
			m, ok := asMap(val)
			if ok {
				if _, hasClass := m["class"]; hasClass {
					cls, _ := num(m["class"])
					alias := classSkill[cls]
					if alias == "" || !validAlias(alias) {
						*warn = append(*warn, fmt.Sprintf("classskill:%v", m["class"]))
						return "", unmapped{key}
					}
					lvl := 1
					if l, ok := minOf(m["level"]); ok {
						lvl = l
					}
					terms = append(terms, fmt.Sprintf("[%s] >= %d", alias, lvl))
					continue
				}
			}
			mn, ok := minOf(val)
			if !ok {
				return "", unmapped{key}
			}
			l, err := leaf(key, mn, warn)
			if err != nil {
				return "", err
			}
			terms = append(terms, l)
		case "item_singleskill":
			s, err := skillExpr(val, singleSkillByID, warn)
			if err != nil {
				return "", err
			}
			terms = append(terms, s)
		case "item_nonclassskill":
			s, err := skillExpr(val, nonClassSkillByID, warn)
			if err != nil {
				return "", err
			}
			terms = append(terms, s)
		case "all_stats":
			mn, ok := minOf(val)
			if !ok {
				return "", unmapped{"all_stats"}
			}
			terms = append(terms, fmt.Sprintf("([strength] >= %d && [dexterity] >= %d && [vitality] >= %d && [energy] >= %d)", mn, mn, mn, mn))
		case "item_skillongethit":
			// A chance-to-cast-when-struck proc. The exact skill/level/chance is
			// encoded per-proc and not addressable in NIP, so match on presence
			// of an on-get-hit proc.
			terms = append(terms, "[itemskillongethit] >= 1")
		case "item_skillonattack":
			// Chance-to-cast-on-attack proc; match on presence (see above).
			terms = append(terms, "[itemskillonattack] >= 1")
		case "item_aura":
			// "+N to a given aura when equipped". The aura skill is in the stat
			// layer and not addressable in NIP; match on aura level (the item is
			// also pinned by base+quality, so this only refines).
			lvl := 1
			if m, ok := asMap(val); ok {
				if l, ok := minOf(m["level"]); ok {
					lvl = l
				}
			}
			terms = append(terms, fmt.Sprintf("[itemaura] >= %d", lvl))
		case "item_addskill_tab":
			entries := []any{val}
			if lst, ok := val.([]any); ok {
				entries = lst
			}
			var subs []string
			for _, e := range entries {
				m, ok := asMap(e)
				if !ok {
					return "", unmapped{key}
				}
				tab, _ := num(m["tab"])
				alias := tabAlias[tab]
				if alias == "" || !validAlias(alias) {
					*warn = append(*warn, fmt.Sprintf("skilltab:%v", m["tab"]))
					return "", unmapped{key}
				}
				lvl := 1
				if l, ok := minOf(m["level"]); ok {
					lvl = l
				}
				subs = append(subs, fmt.Sprintf("[%s] >= %d", alias, lvl))
			}
			if len(subs) == 1 {
				terms = append(terms, subs[0])
			} else {
				terms = append(terms, "("+strings.Join(subs, " || ")+")")
			}
		default:
			mn, ok := minOf(val)
			if !ok {
				return "", unmapped{key}
			}
			l, err := leaf(key, mn, warn)
			if err != nil {
				return "", err
			}
			terms = append(terms, l)
		}
	}
	return strings.Join(terms, " && "), nil
}

func subExprs(v any, warn *[]string) ([]string, error) {
	lst, ok := v.([]any)
	if !ok {
		return nil, unmapped{"non-list compound"}
	}
	var out []string
	for _, e := range lst {
		m, ok := asMap(e)
		if !ok {
			return nil, unmapped{"non-map compound element"}
		}
		s, err := nodeExpr(m, warn)
		if err != nil {
			return nil, err
		}
		if s == "" {
			return nil, unmapped{"empty compound element"}
		}
		out = append(out, s)
	}
	return out, nil
}

func socketExpr(ns any) string {
	if ns == nil {
		return ""
	}
	if lst, ok := ns.([]any); ok {
		var opts []string
		for _, v := range lst {
			if n, ok := num(v); ok {
				opts = append(opts, fmt.Sprintf("[sockets] == %d", n))
			}
		}
		return "(" + strings.Join(opts, " || ") + ")"
	}
	if m, ok := asMap(ns); ok {
		var bits []string
		if n, ok := num(m["min"]); ok {
			bits = append(bits, fmt.Sprintf("[sockets] >= %d", n))
		}
		if n, ok := num(m["max"]); ok {
			bits = append(bits, fmt.Sprintf("[sockets] <= %d", n))
		}
		if len(bits) == 0 {
			return ""
		}
		return "(" + strings.Join(bits, " && ") + ")"
	}
	if n, ok := num(ns); ok {
		return fmt.Sprintf("[sockets] == %d", n)
	}
	return ""
}

func ruleFor(selector string, e map[string]any, warn *[]string) (string, bool) {
	expr, err := nodeExpr(e, warn)
	if err != nil {
		return fmt.Sprintf("// TODO [%s has no NIP equivalent]: %v", err.Error(), e["name"]), true
	}
	rule := selector
	if expr != "" {
		rule += "  # " + expr
	}
	name, _ := e["name"].(string)
	return fmt.Sprintf("%s   // %s", rule, name), false
}

// Compile turns the filter into NIP rule lines.
func Compile(f Filter) Result {
	res := Result{TODO: map[string]int{}}
	warn := &res.Warnings
	for cat, entries := range f {
		switch {
		case cat == "runes":
			res.Lines = append(res.Lines, "// runes")
			for _, e := range entries {
				if name, _ := e["name"].(string); name != "" && e["min_tier"] == nil {
					res.Lines = append(res.Lines, fmt.Sprintf("[name] == %s", nipName(name)))
					continue
				}
				lo, hi := 1, 33
				if n, ok := num(e["min_tier"]); ok {
					lo = n
				}
				if n, ok := num(e["max_tier"]); ok {
					hi = n
				}
				for t := max(lo, 1); t <= min(hi, 33); t++ {
					res.Lines = append(res.Lines, fmt.Sprintf("[name] == %srune", runes[t-1]))
				}
			}
		case cat == "gems":
			res.Lines = append(res.Lines, "// gems")
			for _, e := range entries {
				if name, _ := e["name"].(string); name != "" {
					res.Lines = append(res.Lines, fmt.Sprintf("[name] == %s", nipName(name)))
				}
				if qs, ok := e["quality"].([]any); ok {
					for _, q := range qs {
						if s, ok := q.(string); ok {
							res.Lines = append(res.Lines, fmt.Sprintf("[type] == %sgem", nipName(s)))
						}
					}
				}
			}
		case cat == "potions" || cat == "quest":
			// Code-matched consumables / quest items (uber keys, essences,
			// token, organs, full potions). No quality constraint.
			res.Lines = append(res.Lines, "// "+cat)
			for _, e := range entries {
				name, _ := e["name"].(string)
				for _, b := range baseSelectors(e, warn) {
					res.Lines = append(res.Lines, fmt.Sprintf("%s   // %s", b, name))
				}
			}
		case quality[cat] != "" || typeQuality[cat] != "":
			// uniques/sets match by base name + [quality]==unique|set; rares/
			// magic/bases match by base name or item type + the matching
			// quality. Selectors (name/codes/types + ethereal + tier) expand
			// into one or more NIP prefixes, each carrying the same stat expr.
			q := quality[cat]
			if q == "" {
				q = typeQuality[cat]
			}
			res.Lines = append(res.Lines, "// "+cat)
			for _, e := range entries {
				sels := entrySelectors(q, e, warn)
				if len(sels) == 0 {
					continue
				}
				name, _ := e["name"].(string)
				expr, err := nodeExpr(e, warn)
				if err != nil {
					res.Lines = append(res.Lines, fmt.Sprintf("// TODO [%s has no NIP equivalent]: %v", err.Error(), name))
					res.TODO[cat]++
					continue
				}
				for _, sel := range sels {
					rule := sel
					if expr != "" {
						rule += "  # " + expr
					}
					res.Lines = append(res.Lines, fmt.Sprintf("%s   // %s", rule, name))
				}
			}
		}
	}
	return res
}

// Parse loads a itemfilter from YAML bytes.
func Parse(b []byte) (Filter, error) {
	var f Filter
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	return f, nil
}

// CompileToNIP parses YAML and returns the NIP file contents.
func CompileToNIP(yamlBytes []byte) (string, Result, error) {
	f, err := Parse(yamlBytes)
	if err != nil {
		return "", Result{}, err
	}
	res := Compile(f)
	header := "// Generated from a itemfilter by lilith (internal/itemfilter).\n"
	return header + strings.Join(res.Lines, "\n") + "\n", res, nil
}
