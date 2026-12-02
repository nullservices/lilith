package run

import (
	"fmt"
	"sync"

	"d2rm.local/lilith/internal/context"

	"github.com/hectorgimenez/d2go/pkg/data/difficulty"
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

	build := soloPlayBuildFor(s.ctx.CharacterCfg.Character.Class)
	lvl, _ := s.ctx.Data.PlayerUnit.FindStat(stat.Level, 0)
	effRes := s.effectiveMinResist()
	tier := build.pickTier(lvl.Value, effRes)
	if len(tier.runs) == 0 {
		return fmt.Errorf("soloplay: no farm targets for %s at level %d", build.name, lvl.Value)
	}

	target := nextSoloPlayTarget(build.name, len(tier.runs))
	runName := tier.runs[target]
	s.ctx.Logger.Info("SoloPlay: farming toward gear",
		"build", build.name, "run", string(runName), "level", lvl.Value, "effRes", effRes)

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
