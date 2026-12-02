package character

import "testing"

func TestIsLevelingClass(t *testing.T) {
	leveling := []string{
		"sorceress_leveling", "barb_leveling", "druid_leveling", "amazon_leveling",
		"warlock_leveling", "necromancer", "paladin", "assassin",
	}
	for _, c := range leveling {
		if !isLevelingClass(c) {
			t.Errorf("isLevelingClass(%q) = false, want true", c)
		}
	}
	// "barb" doubles as the Berserker alias, so it must stay run-gated; the
	// endgame builds must not be treated as leveling.
	notLeveling := []string{"barb", "sorceress", "hammerdin", "foh", "berserker", "trapsin", ""}
	for _, c := range notLeveling {
		if isLevelingClass(c) {
			t.Errorf("isLevelingClass(%q) = true, want false", c)
		}
	}
}
