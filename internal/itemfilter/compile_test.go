package itemfilter

import (
	"strings"
	"testing"
)

func TestCompileCompound(t *testing.T) {
	y := []byte(`
uniques:
  - name: Shako
    item_allskills: {min: 2}
  - name: Crown of Ages
    all_of:
      - all_resist: {min: 20}
      - item_numsockets: {min: 1}
rares:
  - name: Rare Caster Amulet
    codes: [amu]
    item_fastercastrate: {min: 10}
    at_least:
      count: 2
      of:
        - strength: {min: 25}
        - all_resist: {min: 15}
runes:
  - name: High Runes
    min_tier: 30
    max_tier: 33
`)
	out, res, err := CompileToNIP(y)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	// uniques by name
	if !strings.Contains(out, "[name] == shako && [quality] == unique") {
		t.Error("missing Shako unique rule")
	}
	// all_of -> &&
	if !strings.Contains(out, "[allres] >= 20") || !strings.Contains(out, "[sockets] >= 1") {
		t.Errorf("all_of not compiled:\n%s", out)
	}
	// rare by base code -> base name, with at_least ternary sum
	if !strings.Contains(out, "[name] == amulet && [quality] == rare") {
		t.Errorf("rare base-code not resolved:\n%s", out)
	}
	if !strings.Contains(out, "? 1 : 0") || !strings.Contains(out, ") >= 2") {
		t.Errorf("at_least not compiled to ternary sum:\n%s", out)
	}
	// rune tier range -> rune names (30..33 = sur,ber,jah,cham,zod -> actually 30=ber)
	if !strings.Contains(out, "[name] == berrune") || !strings.Contains(out, "[name] == zodrune") {
		t.Errorf("rune tier range not expanded:\n%s", out)
	}
	if len(res.Lines) == 0 {
		t.Error("no lines produced")
	}
}

func TestStatAliasMapping(t *testing.T) {
	if a, ok := mapStat("item_fastercastrate"); !ok || a != "itemfastercastrate" {
		t.Errorf("item_fastercastrate -> %q ok=%v", a, ok)
	}
	if a, ok := mapStat("all_resist"); !ok || a != "allres" {
		t.Errorf("all_resist -> %q ok=%v", a, ok)
	}
	if _, ok := mapStat("not_a_real_stat_xyz"); ok {
		t.Error("bogus stat should not map")
	}
}
