package run

import "testing"

func TestSoloPlayPickTier(t *testing.T) {
	b := hammerdinSoloPlay
	// Fresh in Hell (low level, negative effective res) -> lowest tier.
	if got := b.pickTier(72, -40); got.minLevel != 0 {
		t.Errorf("fresh char got tier minLevel=%d, want 0", got.minLevel)
	}
	// Resistances up, mid level -> middle tier.
	if got := b.pickTier(78, 40); got.minLevel != 75 {
		t.Errorf("mid char got tier minLevel=%d, want 75", got.minLevel)
	}
	// Strong -> top tier.
	if got := b.pickTier(90, 75); got.minLevel != 82 {
		t.Errorf("strong char got tier minLevel=%d, want 82", got.minLevel)
	}
	// Under-resisted stays on the low tier even at high level.
	if got := b.pickTier(90, 0); got.minLevel != 0 {
		t.Errorf("under-resisted char got tier minLevel=%d, want 0", got.minLevel)
	}
}

func TestSoloPlayRotationCycles(t *testing.T) {
	soloPlayRotation = map[string]int{}
	seen := map[int]bool{}
	for i := 0; i < 3; i++ {
		seen[nextSoloPlayTarget("Test", 3)] = true
	}
	if len(seen) != 3 {
		t.Errorf("rotation did not cover all 3 targets in 3 calls: %v", seen)
	}
	// Wraps back to 0.
	if n := nextSoloPlayTarget("Test", 3); n != 0 {
		t.Errorf("rotation did not wrap: got %d, want 0", n)
	}
}

func TestSoloPlayBuildFor(t *testing.T) {
	if soloPlayBuildFor("hammerdin").name != "Hammerdin" {
		t.Error("hammerdin should map to the Hammerdin build")
	}
	if len(soloPlayBuildFor("blizzard_unknown").ladder) == 0 {
		t.Error("unknown class should still get the generic ladder")
	}
	for _, c := range []string{"sorceress", "necromancer", "javazon", "berserker", "trapsin", "winddruid", "foh", "smiter"} {
		if len(soloPlayBuildFor(c).wishlist) == 0 {
			t.Errorf("class %q should have a BiS wishlist", c)
		}
	}
	// Every leveling class id (what a fresh character on soloplay carries)
	// must resolve to a wishlist so gear-gap farming works for all classes.
	levelingIDs := []string{
		"paladin", "sorceress_leveling", "necromancer", "assassin",
		"druid_leveling", "amazon_leveling", "barb_leveling", "warlock_leveling",
	}
	for _, c := range levelingIDs {
		if len(soloPlayBuildFor(c).wishlist) == 0 {
			t.Errorf("leveling class %q should have a BiS wishlist for SoloPlay", c)
		}
	}
}

func TestScoreFarmTargetDirectsByNeed(t *testing.T) {
	// Needs runes: Countess (pure rune source) should beat Pindleskin (uniques only).
	runesNeeded := gearNeeds{needRunes: true, uniqueGaps: 5}
	if scoreFarmTarget("countess", runesNeeded) <= scoreFarmTarget("pindleskin", runesNeeded) {
		t.Error("with runes needed, Countess should outscore Pindleskin")
	}
	// Travincal (gold/HR) should beat a pure gear boss when runes are the need.
	if scoreFarmTarget("travincal", runesNeeded) <= scoreFarmTarget("pindleskin", runesNeeded) {
		t.Error("with runes needed, Travincal should outscore Pindleskin")
	}
	// Fully geared (no needs): everything stays at the base score so the
	// ladder just rotates.
	none := gearNeeds{}
	if scoreFarmTarget("mephisto", none) != scoreFarmTarget("pindleskin", none) {
		t.Error("with no needs, all targets should tie at the base score")
	}
	// Only unique gaps (runewords done): the broad unique farms lead.
	uniqOnly := gearNeeds{needRunes: false, uniqueGaps: 4}
	if scoreFarmTarget("mephisto", uniqOnly) <= scoreFarmTarget("travincal", uniqOnly) {
		t.Error("with only unique gaps, Mephisto should outscore Travincal")
	}
}

func TestPickUberChain(t *testing.T) {
	none := [3]int{}
	// Too weak / under-geared -> no Uber chasing.
	if _, ok := pickUberChain(84, 75, 2, [3]int{3, 3, 3}, [3]int{1, 1, 1}, false); ok {
		t.Error("level 84 should not attempt Ubers")
	}
	if _, ok := pickUberChain(90, 60, 2, none, none, false); ok {
		t.Error("low resists should not attempt Ubers")
	}
	if _, ok := pickUberChain(90, 80, 9, none, none, false); ok {
		t.Error("under-geared (many gaps) should not attempt Ubers")
	}
	// Already has the Torch -> back to gear farming.
	if _, ok := pickUberChain(95, 80, 1, [3]int{3, 3, 3}, [3]int{1, 1, 1}, true); ok {
		t.Error("with a Torch, no more Uber chasing")
	}
	// Strong + geared, no keys -> farm the Terror key (Countess).
	if r, ok := pickUberChain(90, 80, 2, none, none, false); !ok || r != "countess" {
		t.Errorf("no keys -> Countess, got %q ok=%v", r, ok)
	}
	// Keys ready -> Organs.
	if r, ok := pickUberChain(90, 80, 2, [3]int{3, 3, 3}, none, false); !ok || r != "uber_organs" {
		t.Errorf("keys ready -> uber_organs, got %q", r)
	}
	// Organs ready -> Uber Tristram (pandemonium).
	if r, ok := pickUberChain(90, 80, 2, [3]int{3, 3, 3}, [3]int{1, 1, 1}, false); !ok || r != "uber_torch" {
		t.Errorf("organs ready -> uber_torch, got %q", r)
	}
	// Missing only the Hate key -> Summoner.
	if r, ok := pickUberChain(90, 80, 2, [3]int{3, 0, 3}, none, false); !ok || r != "summoner" {
		t.Errorf("missing hate key -> summoner, got %q", r)
	}
}
