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
}
