package run

import "d2rm.local/lilith/internal/config"

// SoloPlay progression data. A build defines a farm ladder (which content to
// run at each power level) and a BiS wishlist (the gear it works toward). The
// ladder drives Phase 1 target selection; the wishlist is used by the
// auto-equip bias and, later, gear-gap-directed farming.
//
// Reference: the Hammerdin list matches the standard kolbot/SoloPlay
// progression.

// farmTier is a set of farm runs unlocked once the character reaches minLevel
// and minEffRes (effective resistance, i.e. after the difficulty penalty).
type farmTier struct {
	minLevel  int
	minEffRes int
	runs      []config.Run
}

// gearTier lists the preferred bases for a slot, best-first: the final entries
// are the BiS targets, earlier ones are serviceable interim gear.
type soloPlayBuild struct {
	name     string
	ladder   []farmTier          // ordered low -> high; the highest met tier is used
	wishlist map[string][]string // equip slot -> preferred item/runeword names, best last
}

// pickTier returns the highest ladder tier the character qualifies for.
func (b soloPlayBuild) pickTier(level, effRes int) farmTier {
	best := b.ladder[0]
	for _, t := range b.ladder {
		if level >= t.minLevel && effRes >= t.minEffRes {
			best = t
		}
	}
	return best
}

// genericLadder is the class-agnostic farm progression (these are universal
// farm spots). Any build without its own ladder uses this.
var genericLadder = []farmTier{
	// Fresh in the difficulty: safe, fast, rune/gear targets.
	{minLevel: 0, minEffRes: -200, runs: []config.Run{
		config.CountessRun, config.AndarielRun, config.PindleskinRun, config.TravincalRun}},
	// Resistances coming together: add the gear bosses.
	{minLevel: 75, minEffRes: 30, runs: []config.Run{
		config.CountessRun, config.AndarielRun, config.MephistoRun, config.PitRun,
		config.PindleskinRun, config.NihlathakRun, config.TravincalRun}},
	// Strong: the high-value endgame farms.
	{minLevel: 82, minEffRes: 60, runs: []config.Run{
		config.MephistoRun, config.PitRun, config.DiabloRun, config.BaalRun,
		config.PindleskinRun, config.NihlathakRun, config.TravincalRun}},
}

// hammerdinSoloPlay is the pilot build: standard Hammerdin BiS progression.
var hammerdinSoloPlay = soloPlayBuild{
	name:   "Hammerdin",
	ladder: genericLadder,
	wishlist: map[string][]string{
		"head":     {"Lore", "Peasant Crown", "Harlequin Crest"},
		"torso":    {"Smoke", "Skin of the Vipermagi", "Enigma"},
		"right_arm": {"Ancients' Pledge", "Spirit", "Herald of Zakarum"}, // shield
		"left_arm":  {"Insight", "Spirit", "Heart of the Oak"},           // weapon
		"gloves":   {"Magefist"},
		"tgloves":  {"Magefist"},
		"belt":     {"Arachnid Mesh"},
		"tbelt":    {"Arachnid Mesh"},
		"feet":     {"Sandstorm Trek"},
		"neck":     {"Mara's Kaleidoscope"},
		"left_ring":  {"Stone of Jordan", "Ravenfrost", "Dwarf Star"},
		"right_ring": {"Stone of Jordan", "Ravenfrost", "Dwarf Star"},
	},
}

// soloPlayBuildFor picks the progression for a character class. The Hammerdin
// is the pilot; other classes use the generic ladder (no wishlist yet).
func soloPlayBuildFor(class string) soloPlayBuild {
	switch class {
	case "hammerdin", "foh", "paladin", "smiter", "dragondin":
		return hammerdinSoloPlay
	default:
		return soloPlayBuild{name: class, ladder: genericLadder}
	}
}
