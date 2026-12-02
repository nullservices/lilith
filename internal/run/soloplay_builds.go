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


// Common wishlist fragments. Entries are best-last (interim -> BiS).
var (
	casterRings = []string{"Stone of Jordan", "Ravenfrost", "Dwarf Star"}
	meleeRings  = []string{"Ravenfrost", "Stone of Jordan"}
)

// casterWishlist is the shared caster BiS (sorc/druid/necro/trapsin/FoH):
// Shako, Enigma, Spirit, Magefist, Arachnid, Sandstorm, Mara's. Weapon and
// shield are filled per build.
func casterWishlist(weapon, shield []string) map[string][]string {
	return map[string][]string{
		"head":       {"Lore", "Harlequin Crest"},
		"torso":      {"Smoke", "Skin of the Vipermagi", "Enigma"},
		"left_arm":   weapon,
		"right_arm":  shield,
		"gloves":     {"Magefist"},
		"tgloves":    {"Magefist"},
		"belt":       {"Arachnid Mesh"},
		"tbelt":      {"Arachnid Mesh"},
		"feet":       {"Sandstorm Trek"},
		"neck":       {"Mara's Kaleidoscope"},
		"left_ring":  casterRings,
		"right_ring": casterRings,
	}
}

// meleeWishlist is the shared melee BiS (barb/smiter/javazon): tri-res/FHR
// armor and belt, Gore Rider boots, leech rings.
func meleeWishlist(head, weapon, shield, ammy []string) map[string][]string {
	return map[string][]string{
		"head":       head,
		"torso":      {"Smoke", "Fortitude", "Enigma"},
		"left_arm":   weapon,
		"right_arm":  shield,
		"gloves":     {"Dracul's Grasp"},
		"tgloves":    {"Dracul's Grasp"},
		"belt":       {"Verdungo's Hearty Cord", "Arachnid Mesh"},
		"tbelt":      {"Verdungo's Hearty Cord", "Arachnid Mesh"},
		"feet":       {"Gore Rider"},
		"neck":       ammy,
		"left_ring":  meleeRings,
		"right_ring": meleeRings,
	}
}

var (
	blizzSorcWishlist  = casterWishlist([]string{"Spirit", "Heart of the Oak"}, []string{"Spirit", "Spirit"})
	windDruidWishlist  = casterWishlist([]string{"Spirit", "Heart of the Oak"}, []string{"Spirit"})
	necroWishlist      = casterWishlist([]string{"Spirit", "Heart of the Oak"}, []string{"Spirit"})
	trapsinWishlist    = casterWishlist([]string{"Spirit"}, []string{"Spirit"})
	fohWishlist        = casterWishlist([]string{"Insight", "Heart of the Oak"}, []string{"Ancients' Pledge", "Spirit", "Herald of Zakarum"})
	warlockWishlist    = casterWishlist([]string{"Spirit", "Heart of the Oak"}, []string{"Spirit"})

	javazonWishlist = meleeWishlist(
		[]string{"Harlequin Crest"}, []string{"Titan's Revenge"}, []string{"Spirit"},
		[]string{"Highlord's Wrath", "Mara's Kaleidoscope"})
	barbWishlist = meleeWishlist(
		[]string{"Arreat's Face", "Harlequin Crest"}, []string{"Grief"}, []string{"Spirit"},
		[]string{"Highlord's Wrath", "Mara's Kaleidoscope"})
	smiterWishlist = meleeWishlist(
		[]string{"Harlequin Crest"}, []string{"Grief"}, []string{"Herald of Zakarum", "Exile"},
		[]string{"Highlord's Wrath", "Mara's Kaleidoscope"})
)

// soloPlayBuildFor picks the progression for a character class. The Hammerdin
// is the pilot; other classes use the generic ladder (no wishlist yet).
func soloPlayBuildFor(class string) soloPlayBuild {
	wl := func(name string, w map[string][]string) soloPlayBuild {
		return soloPlayBuild{name: name, ladder: genericLadder, wishlist: w}
	}
	switch class {
	case "hammerdin", "paladin", "dragondin":
		return hammerdinSoloPlay
	case "foh":
		return wl("FoH Paladin", fohWishlist)
	case "smiter":
		return wl("Smiter", smiterWishlist)
	case "sorceress", "fireballsorc", "nova", "hydraorb", "lightsorc", "sorceress_leveling":
		return wl("Sorceress", blizzSorcWishlist)
	case "winddruid", "druid_leveling":
		return wl("Wind Druid", windDruidWishlist)
	case "necromancer":
		return wl("Necromancer", necroWishlist)
	case "trapsin", "mosaic", "assassin":
		return wl("Trap Assassin", trapsinWishlist)
	case "javazon", "amazon_leveling":
		return wl("Javazon", javazonWishlist)
	case "abyss_warlock", "blades_warlock", "warlock", "warlock_leveling":
		return wl("Warlock", warlockWishlist)
	case "berserker", "whirlwind_barb", "warcry_barb", "barb", "barb_leveling":
		return wl("Barbarian", barbWishlist)
	default:
		return soloPlayBuild{name: class, ladder: genericLadder}
	}
}

// runCaps rates how well a farm run supplies each gear source (0 = none,
// 3 = a primary source). Used to steer SoloPlay toward the farm that best
// fills the character's current gear gaps.
type runCaps struct {
	runes   int
	gold    int // for gambling / high-rune chance (Travincal council)
	uniques int
}

var runCapabilities = map[config.Run]runCaps{
	config.CountessRun:   {runes: 3, uniques: 1},
	config.TravincalRun:  {gold: 3, runes: 1, uniques: 1},
	config.MephistoRun:   {uniques: 3, runes: 2},
	config.AndarielRun:   {uniques: 2, runes: 1},
	config.PitRun:        {uniques: 3, runes: 1},
	config.PindleskinRun: {uniques: 2},
	config.NihlathakRun:  {uniques: 2},
	config.DiabloRun:     {uniques: 2},
	config.BaalRun:       {uniques: 2},
}

// knownRunewords is the set of wishlist entries that are runewords, so a gap in
// one of those slots means the character still needs runes.
var knownRunewords = map[string]bool{
	"ancients' pledge": true, "spirit": true, "insight": true, "lore": true,
	"smoke": true, "enigma": true, "heart of the oak": true, "call to arms": true,
	"treachery": true, "stealth": true, "bulwark": true, "hustle": true,
}

// gearNeeds summarizes what the character is still missing.
type gearNeeds struct {
	needRunes  bool // a wishlist runeword slot is unfilled
	uniqueGaps int  // wishlist slots with no target item yet
}

// scoreFarmTarget rates a farm run for the current gear needs. Pure so it is
// unit-tested; higher is better. Every run keeps a base score so the ladder
// still rotates when there is nothing specific to chase.
func scoreFarmTarget(run config.Run, needs gearNeeds) float64 {
	c := runCapabilities[run]
	score := 1.0
	if needs.needRunes {
		score += float64(c.runes)*2.0 + float64(c.gold)*1.5
	}
	if needs.uniqueGaps > 0 {
		g := needs.uniqueGaps
		if g > 4 {
			g = 4
		}
		score += float64(c.uniques) * float64(g) / 4.0 * 2.0
	}
	return score
}
