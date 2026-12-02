package run

import (
	"fmt"
	"strings"
	"sync"

	"d2rm.local/lilith/internal/config"
	"d2rm.local/lilith/internal/context"

	"github.com/hectorgimenez/d2go/pkg/data/difficulty"
	"github.com/hectorgimenez/d2go/pkg/data/item"
	"github.com/hectorgimenez/d2go/pkg/data/quest"
	"github.com/hectorgimenez/d2go/pkg/data/stat"
)

// SoloPlay is an autonomous progression run: each game it assesses the
// character and picks the farm target that best advances it toward its build's
// BiS, then delegates to that existing run. Phase 1 selects by power (level and
// effective resistances) from the build's farm ladder; gear-gap-directed
// selection follows in a later phase. Auto-equip, runeword crafting and the
// cube recipes already run in town and gear the character toward the wishlist.
type SoloPlay struct {
	ctx *context.Status
}

func NewSoloPlay() *SoloPlay {
	return &SoloPlay{ctx: context.Get()}
}

func (s SoloPlay) Name() string {
	return "SoloPlay"
}

func (s SoloPlay) CheckConditions(*RunParameters) SequencerResult {
	return SequencerOk
}

// soloPlayRotation remembers, per build, which farm target to run next so the
// bot cycles through the tier's targets instead of repeating one.
var (
	soloPlayRotationMu sync.Mutex
	soloPlayRotation   = map[string]int{}
)

func (s SoloPlay) Run(params *RunParameters) error {
	s.ctx.RefreshGameData()

	// Level first: until the campaign is complete (Hell Baal), SoloPlay runs
	// the leveling sequence. The leveling character carries the whole arc
	// (for the Paladin it is already a Hammerdin), then SoloPlay switches to
	// gearing toward BiS.
	if !s.levelingComplete() {
		s.ctx.Logger.Info("SoloPlay: still leveling, running the leveling sequence")
		if r := BuildRun(string(config.LevelingRun)); r != nil {
			return r.Run(params)
		}
	}

	build := soloPlayBuildFor(s.ctx.CharacterCfg.Character.Class)
	lvl, _ := s.ctx.Data.PlayerUnit.FindStat(stat.Level, 0)
	effRes := s.effectiveMinResist()
	needs := s.assessGear(build)

	// Endgame: when strong, geared and without a Hellfire Torch, chase it
	// through the Uber chain (farm keys -> make organs -> Uber Tristram).
	if r, ok := s.uberChainRun(needs, lvl.Value, effRes); ok {
		s.ctx.Logger.Info("SoloPlay: Uber/Torch chase", "run", string(r), "level", lvl.Value)
		if run := BuildRun(string(r)); run != nil {
			return run.Run(params)
		}
	}

	tier := build.pickTier(lvl.Value, effRes)
	if len(tier.runs) == 0 {
		return fmt.Errorf("soloplay: no farm targets for %s at level %d", build.name, lvl.Value)
	}

	// Score the tier's targets by how well each fills the current gear gaps,
	// then rotate among the best to keep variety. Early on (runeword slots
	// empty) this favours rune/gold farms; as gear fills it favours the broad
	// unique farms.
	best, bestScore := []config.Run(nil), -1.0
	for _, r := range tier.runs {
		sc := scoreFarmTarget(r, needs)
		switch {
		case sc > bestScore+0.001:
			best, bestScore = []config.Run{r}, sc
		case sc > bestScore-0.001:
			best = append(best, r)
		}
	}
	if len(best) == 0 {
		best = tier.runs
	}
	runName := best[nextSoloPlayTarget(build.name, len(best))]
	s.ctx.Logger.Info("SoloPlay: farming toward gear",
		"build", build.name, "run", string(runName), "level", lvl.Value, "effRes", effRes,
		"needRunes", needs.needRunes, "gearGaps", needs.uniqueGaps)

	r := BuildRun(string(runName))
	if r == nil {
		return fmt.Errorf("soloplay: unknown run %q", runName)
	}
	return r.Run(params)
}

// nextSoloPlayTarget returns the next index in [0,count) for a build, advancing
// the rotation so successive games cycle through the tier's targets.
func nextSoloPlayTarget(build string, count int) int {
	soloPlayRotationMu.Lock()
	defer soloPlayRotationMu.Unlock()
	i := soloPlayRotation[build] % count
	soloPlayRotation[build] = (soloPlayRotation[build] + 1) % count
	return i
}

// effectiveMinResist returns the lowest of fire/cold/lightning resistance after
// the difficulty penalty (0 Normal, -40 Nightmare, -100 Hell), matching how the
// leveling flow measures readiness.
func (s SoloPlay) effectiveMinResist() int {
	penalty := 0
	switch s.ctx.CharacterCfg.Game.Difficulty {
	case difficulty.Nightmare:
		penalty = 40
	case difficulty.Hell:
		penalty = 100
	}
	fr, _ := s.ctx.Data.PlayerUnit.FindStat(stat.FireResist, 0)
	cr, _ := s.ctx.Data.PlayerUnit.FindStat(stat.ColdResist, 0)
	lr, _ := s.ctx.Data.PlayerUnit.FindStat(stat.LightningResist, 0)
	min := fr.Value
	if cr.Value < min {
		min = cr.Value
	}
	if lr.Value < min {
		min = lr.Value
	}
	return min - penalty
}

// assessGear reads the character's owned items (equipped, stash and inventory)
// and reports what the build still needs: whether a wishlist runeword slot is
// unfilled (needs runes) and how many wishlist slots have no target item yet.
func (s SoloPlay) assessGear(b soloPlayBuild) gearNeeds {
	if len(b.wishlist) == 0 {
		return gearNeeds{}
	}
	owned := map[string]bool{}
	for _, loc := range []item.LocationType{
		item.LocationEquipped, item.LocationStash, item.LocationSharedStash, item.LocationInventory,
	} {
		for _, it := range s.ctx.Data.Inventory.ByLocation(loc) {
			if it.RunewordName != "" {
				owned[strings.ToLower(string(it.RunewordName))] = true
			}
			if it.IdentifiedName != "" {
				owned[strings.ToLower(it.IdentifiedName)] = true
			}
		}
	}

	needs := gearNeeds{}
	for _, entries := range b.wishlist {
		filled := false
		for _, name := range entries {
			if owned[strings.ToLower(name)] {
				filled = true
				break
			}
		}
		if filled {
			continue
		}
		needs.uniqueGaps++
		for _, name := range entries {
			if knownRunewords[strings.ToLower(name)] {
				needs.needRunes = true
				break
			}
		}
	}
	return needs
}

// levelingComplete reports whether the character has finished the leveling
// campaign: Hell difficulty with Baal (Eve of Destruction) dead. Before that,
// SoloPlay keeps leveling.
func (s SoloPlay) levelingComplete() bool {
	if s.ctx.CharacterCfg.Game.Difficulty != difficulty.Hell {
		return false
	}
	return s.ctx.Data.Quests[quest.Act5EveOfDestruction].Completed()
}

// uberChainRun returns the next Uber/Torch step when the character is strong,
// reasonably geared and still lacks a Hellfire Torch: Uber Tristram if the
// organs are ready, the organ farm if the keys are ready, otherwise the key
// run for a missing key. Returns ok=false to fall back to normal gear farming.
func (s SoloPlay) uberChainRun(needs gearNeeds, level, effRes int) (config.Run, bool) {
	keys, organs, hasTorch := s.uberInventory()
	return pickUberChain(level, effRes, needs.uniqueGaps, keys, organs, hasTorch)
}

// pickUberChain is the pure decision for the Uber/Torch chase, so it is
// unit-tested. keys/organs are counts of {Terror,Hate,Destruction} and
// {Brain,Horn,Eye}.
func pickUberChain(level, effRes, gearGaps int, keys, organs [3]int, hasTorch bool) (config.Run, bool) {
	// Ubers punish weak or under-geared characters; keep farming gear first.
	if hasTorch || level < 85 || effRes < 70 || gearGaps > 5 {
		return "", false
	}
	if organs[0] >= 1 && organs[1] >= 1 && organs[2] >= 1 {
		return config.PandemoniumRun, true // organs ready -> Uber Tristram for the Torch
	}
	if keys[0] >= 3 && keys[1] >= 3 && keys[2] >= 3 {
		return config.OrgansRun, true // keys ready -> make the organs
	}
	switch {
	case keys[0] < 3:
		return config.CountessRun, true // Key of Terror
	case keys[2] < 3:
		return config.NihlathakRun, true // Key of Destruction
	default:
		return config.SummonerRun, true // Key of Hate
	}
}

// uberInventory counts the Uber keys and organs held and whether a Hellfire
// Torch is already owned.
func (s SoloPlay) uberInventory() (keys [3]int, organs [3]int, hasTorch bool) {
	for _, loc := range []item.LocationType{item.LocationStash, item.LocationSharedStash, item.LocationInventory} {
		for _, it := range s.ctx.Data.Inventory.ByLocation(loc) {
			switch string(it.Name) {
			case "KeyOfTerror":
				keys[0]++
			case "KeyOfHate":
				keys[1]++
			case "KeyOfDestruction":
				keys[2]++
			case "MephistosBrain":
				organs[0]++
			case "DiablosHorn":
				organs[1]++
			case "BaalsEye":
				organs[2]++
			}
			if it.IdentifiedName == "Hellfire Torch" || string(it.Name) == "HellfireTorch" {
				hasTorch = true
			}
		}
	}
	return
}
