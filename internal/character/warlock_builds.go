package character

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/hectorgimenez/d2go/pkg/data"
	"github.com/hectorgimenez/d2go/pkg/data/npc"
	"github.com/hectorgimenez/d2go/pkg/data/skill"
	"github.com/hectorgimenez/d2go/pkg/data/stat"
	"github.com/hectorgimenez/d2go/pkg/data/state"

	"d2rm.local/lilith/internal/action"
	"d2rm.local/lilith/internal/action/step"
	"d2rm.local/lilith/internal/context"
	"d2rm.local/lilith/internal/game"
	"d2rm.local/lilith/internal/pather"
	"d2rm.local/lilith/internal/utils"
)

// Endgame Warlock builds (class ids "abyss_warlock" and "blades_warlock"),
// AbyssWarlock (Abyss caster) and BladesWarlock (Mirrored Blades melee).

const (
	// Hex Siphon upkeep: skipped while the hex
	// state (200) is active, needs 25 mana, retried at most every 3 s and
	// confirmed by polling for up to 1 s.
	hexSiphonState     = state.State(200)
	hexSiphonMinMana   = 25
	hexSiphonRetry     = 3 * time.Second
	hexSiphonConfirm   = time.Second
	warlockMaxLoops    = 3
	abyssMinDistance   = 12 // castOn / kite: attack range 12-18
	abyssMaxDistance   = 18
	abyssDangerDist    = 6
	abyssSafeDist      = 14
	abyssMaxCasts      = 30
	abyssStuckCasts    = 5
	abyssEmergencyPct  = 50 // retreat + heal above the chicken floor (40)
	bladesMeleeMax     = 3
	bladesMaxAttacks   = 40
	bladesEmergencyPct = 35
)

// warlockCore is the shared Warlock toolkit.
type warlockCore struct {
	BaseCharacter
}

var lastHexSiphon time.Time

func (w warlockCore) has(id skill.ID) bool { return w.Data.PlayerUnit.Skills[id].Level > 0 }

func (w warlockCore) mana() int {
	m, _ := w.Data.PlayerUnit.FindStat(stat.Mana, 0)
	return m.Value
}

func (w warlockCore) lifePct() int {
	life, _ := w.Data.PlayerUnit.FindStat(stat.Life, 0)
	maxLife, _ := w.Data.PlayerUnit.FindStat(stat.MaxLife, 0)
	if maxLife.Value == 0 {
		return 100
	}
	return life.Value * 100 / maxLife.Value
}

// renewHexSiphon keeps the Hex Siphon curse aura up (cast on the player).
func (w warlockCore) renewHexSiphon() {
	if !w.has(skill.HexSiphon) || w.Data.PlayerUnit.States.HasState(hexSiphonState) {
		return
	}
	if time.Since(lastHexSiphon) < hexSiphonRetry || w.mana() < hexSiphonMinMana {
		return
	}
	kb, found := w.Data.KeyBindings.KeyBindingForSkill(skill.HexSiphon)
	if !found {
		w.Logger.Debug("Hex Siphon has no key binding")
		return
	}
	lastHexSiphon = time.Now()
	w.HID.PressKeyBinding(kb)
	utils.Sleep(50)
	cx, cy := w.GameReader.GameAreaSizeX/2, w.GameReader.GameAreaSizeY/2
	w.HID.Click(game.RightButton, cx, cy)
	deadline := time.Now().Add(hexSiphonConfirm)
	for time.Now().Before(deadline) {
		w.RefreshGameData()
		if w.Data.PlayerUnit.States.HasState(hexSiphonState) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	w.Logger.Debug("Hex Siphon cast was not confirmed", slog.Bool("hasState", false))
}

// canDash reports whether Blade Warp can be used for movement.
func (w warlockCore) canDash() bool {
	_, found := w.Data.KeyBindings.KeyBindingForSkill(skill.BladeWarp)
	return found && w.has(skill.BladeWarp) && w.mana() > 10
}

func (w warlockCore) killBossWith(bossNPC npc.ID, timeout time.Duration, attack func(id data.UnitID)) error {
	w.Logger.Info(fmt.Sprintf("Starting kill sequence for %v...", bossNPC))
	start := time.Now()
	lastSeen := time.Now()
	for {
		context.Get().PauseIfNotPriority()
		if time.Since(start) > timeout {
			return fmt.Errorf("%v timeout", bossNPC)
		}
		if w.Data.PlayerUnit.IsDead() {
			return nil
		}
		boss, found := w.Data.Monsters.FindOne(bossNPC, data.MonsterTypeUnique)
		if !found {
			// Give up after a short grace instead of idling the whole timeout
			// when the boss never comes into range.
			if time.Since(lastSeen) > 30*time.Second {
				return fmt.Errorf("%v timeout", bossNPC)
			}
			time.Sleep(time.Second)
			continue
		}
		lastSeen = time.Now()
		if boss.Stats[stat.Life] <= 0 {
			w.Logger.Info(fmt.Sprintf("%v has been defeated.", bossNPC))
			return nil
		}
		w.renewHexSiphon()
		attack(boss.UnitID)
		time.Sleep(100 * time.Millisecond)
	}
}

func (w warlockCore) killByName(seq func(func(d game.Data) (data.UnitID, bool), []stat.Resist) error, id npc.ID, t data.MonsterType) error {
	for {
		m, found := w.Data.Monsters.FindOne(id, t)
		if !found || m.Stats[stat.Life] <= 0 {
			return nil
		}
		if err := seq(func(d game.Data) (data.UnitID, bool) {
			m, ok := d.Monsters.FindOne(id, t)
			return m.UnitID, ok
		}, nil); err != nil {
			w.Logger.Warn("kill sequence error", slog.Any("error", err))
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (w warlockCore) killCouncil(seq func(func(d game.Data) (data.UnitID, bool), []stat.Resist) error) error {
	return seq(func(d game.Data) (data.UnitID, bool) {
		for _, m := range d.Monsters.Enemies() {
			if (m.Name == npc.CouncilMember || m.Name == npc.CouncilMember2 || m.Name == npc.CouncilMember3) && m.Stats[stat.Life] > 0 {
				return m.UnitID, true
			}
		}
		return 0, false
	}, nil)
}

// ---------------------------------------------------------------- Abyss

// AbyssWarlock is a ranged caster: Abyss as the main skill, Defilers as
// summons (consumed for life in a pinch), Hex Siphon upkeep and kiting.
type AbyssWarlock struct{ warlockCore }

func (s AbyssWarlock) CheckKeyBindings() []skill.ID {
	var missing []skill.ID
	for _, id := range []skill.ID{skill.Abyss, skill.TomeOfTownPortal} {
		if _, ok := s.Data.KeyBindings.KeyBindingForSkill(id); !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

func (s AbyssWarlock) BuffSkills() []skill.ID {
	var out []skill.ID
	for _, id := range []skill.ID{skill.SummonDefiler, skill.HexSiphon} {
		if _, ok := s.Data.KeyBindings.KeyBindingForSkill(id); ok {
			out = append(out, id)
		}
	}
	return out
}

func (s AbyssWarlock) PreCTABuffSkills() []skill.ID { return nil }

func (s AbyssWarlock) ShouldIgnoreMonster(data.Monster) bool { return false }

// consumeDefiler sacrifices a summon for life when the player is hurt.
func (s AbyssWarlock) consumeDefiler() {
	if !s.has(skill.Consume) || s.lifePct() > 50 {
		return
	}
	for _, m := range s.Data.Monsters {
		if m.IsPet() {
			step.SecondaryAttack(skill.Consume, m.UnitID, 1, step.Distance(1, 20))
			return
		}
	}
}

var lastDefilerSummon time.Time

// maintainDefilers keeps a Defiler summoned so Consume always has fuel (the
//  summonDefilers/targetDefilers upkeep). Cooldown-gated; a no-op
// if the skill is unbound or mana is low.
func (s AbyssWarlock) maintainDefilers() {
	if !s.has(skill.SummonDefiler) || s.mana() < 15 {
		return
	}
	for _, m := range s.Data.Monsters {
		if m.IsPet() {
			return // already have a summon to consume
		}
	}
	if time.Since(lastDefilerSummon) < 5*time.Second {
		return
	}
	kb, ok := s.Data.KeyBindings.KeyBindingForSkill(skill.SummonDefiler)
	if !ok {
		return
	}
	lastDefilerSummon = time.Now()
	s.HID.PressKeyBinding(kb)
	utils.Sleep(50)
	x, y := s.PathFinder.GameCoordsToScreenCords(s.Data.PlayerUnit.Position.X, s.Data.PlayerUnit.Position.Y)
	s.HID.Click(game.RightButton, x, y)
}

// KillMonsterSequence: at most 30 casts per
// target, kite first, reposition when the target's life has not dropped for
// 5 casts, otherwise castOn and wait 50 ms.
func (s AbyssWarlock) KillMonsterSequence(selector func(d game.Data) (data.UnitID, bool), skipOnImmunities []stat.Resist) error {
	casts, previous := 0, data.UnitID(0)
	lastLife, stuck := -1, 0
	for {
		context.Get().PauseIfNotPriority()
		id, found := selector(*s.Data)
		if !found {
			return nil
		}
		if id != previous {
			casts, lastLife, stuck = 0, -1, 0
		}
		if !s.preBattleChecks(id, skipOnImmunities) || casts >= abyssMaxCasts {
			return nil
		}
		monster, found := s.Data.Monsters.FindByID(id)
		if !found {
			return nil
		}
		life, _ := monster.Stats[stat.Life]
		if life <= 0 {
			return nil
		}
		previous = id
		if s.tryEmergencyEscape(monster) {
			continue
		}
		s.maintainDefilers()
		s.consumeDefiler()
		if s.kite(monster) {
			continue
		}
		// Stuck check: same target whose life did not drop for 5 casts.
		if lastLife >= 0 && life >= lastLife {
			stuck++
		} else {
			stuck = 0
		}
		lastLife = life
		if stuck >= abyssStuckCasts {
			stuck = 0
			s.reposition(monster)
			continue
		}
		s.castOn(id)
		time.Sleep(50 * time.Millisecond)
		casts++
	}
}

// castOn renews Hex Siphon, then casts the best affordable skill twice from
// 12-18 range: Abyss (mana > 15), Miasma Chains (> 5), Miasma Bolt (> 2).
// With nothing affordable it waits 300 ms for mana.
func (s AbyssWarlock) castOn(id data.UnitID) {
	s.renewHexSiphon()
	mana := s.mana()
	var sk skill.ID
	switch {
	case s.has(skill.Abyss) && mana > 15:
		sk = skill.Abyss
	case s.has(skill.MiasmaChains) && mana > 5:
		sk = skill.MiasmaChains
	case s.has(skill.MiasmaBolt) && mana > 2:
		sk = skill.MiasmaBolt
	default:
		s.Logger.Debug("Abyss Warlock: not enough mana for any attack skill, waiting")
		time.Sleep(300 * time.Millisecond)
		return
	}
	if sk == skill.Abyss {
		lastAbyssCast = time.Now()
	}
	step.SecondaryAttack(sk, id, 2, step.Distance(abyssMinDistance, abyssMaxDistance))
}

var lastAbyssCast, lastKite time.Time

// kite: at most every 1.2 s, when an enemy is within 6, move to a spot 14
// away from danger that keeps the target in 12-18 range.
func (s AbyssWarlock) kite(target data.Monster) bool {
	if time.Since(lastKite) < 1200*time.Millisecond {
		return false
	}
	if near, _ := action.IsAnyEnemyAroundPlayer(abyssDangerDist); !near {
		return false
	}
	pos, ok := action.FindSafePosition(target, abyssDangerDist, abyssSafeDist, abyssMinDistance, abyssMaxDistance)
	if !ok {
		return false
	}
	s.Logger.Debug("Abyss Warlock: kiting", slog.Any("to", pos))
	_ = step.MoveTo(pos, step.WithIgnoreMonsters())
	lastKite = time.Now()
	return true
}

// tryEmergencyEscape breaks off when life enters the danger band (above the
// chicken floor): dump a Defiler for life and retreat well beyond normal kite
// range so a boss's burst/poison (e.g. Andariel) can't ride health down to a
// chicken. Reports whether it acted.
// emergencyEscapePct is the HP% at which the in-place escape triggers. It is
// kept just ABOVE the town-chicken threshold so the Warlock heals in place
// first, instead of the generic "Town chicken" TP-to-town interrupting a boss
// kill (which blows the boss timeout).
func (s AbyssWarlock) emergencyEscapePct() int {
	t := abyssEmergencyPct
	if tc := s.Data.CharacterCfg.Health.TownChickenAt; tc > 0 && tc+5 > t {
		t = tc + 5
	}
	return t
}

func (s AbyssWarlock) tryEmergencyEscape(target data.Monster) bool {
	if s.lifePct() > s.emergencyEscapePct() {
		return false
	}
	s.consumeDefiler() // sacrifice a summon for life if one is up
	pos, ok := action.FindSafePosition(target, abyssDangerDist, abyssSafeDist+10, abyssMaxDistance, abyssMaxDistance+12)
	if !ok {
		return false
	}
	s.Logger.Info("Abyss Warlock: emergency escape", slog.Int("lifePct", s.lifePct()))
	_ = step.MoveTo(pos, step.WithIgnoreMonsters())
	return true
}

// reposition moves to a fresh casting spot when the target stops taking damage.
func (s AbyssWarlock) reposition(target data.Monster) {
	pos, ok := action.FindSafePosition(target, abyssDangerDist, abyssSafeDist, abyssMinDistance, abyssMaxDistance)
	if !ok {
		s.Logger.Debug("Abyss Warlock: no reposition spot found")
		return
	}
	s.Logger.Debug("Abyss Warlock: target not taking damage, repositioning", slog.Any("to", pos))
	_ = step.MoveTo(pos, step.WithIgnoreMonsters(), step.WithDistanceToFinish(2))
	lastKite = time.Now()
}

func (s AbyssWarlock) attackBoss(id data.UnitID) {
	// Bosses (Andariel etc.) run through killBossWith -> attackBoss, not
	// KillMonsterSequence, so the emergency escape must be checked here too or
	// it never fires in a boss fight.
	if m, ok := s.Data.Monsters.FindByID(id); ok && s.tryEmergencyEscape(m) {
		return // escaped to heal in place; re-engage next tick
	}
	s.castOn(id)
}

func (s AbyssWarlock) boss(id npc.ID) error { return s.killBossWith(id, 3*time.Minute, s.attackBoss) }
func (s AbyssWarlock) byName(id npc.ID, t data.MonsterType) error {
	return s.killByName(s.KillMonsterSequence, id, t)
}
func (s AbyssWarlock) KillCountess() error {
	return s.byName(npc.DarkStalker, data.MonsterTypeSuperUnique)
}
func (s AbyssWarlock) KillAndariel() error { return s.boss(npc.Andariel) }
func (s AbyssWarlock) KillSummoner() error { return s.byName(npc.Summoner, data.MonsterTypeUnique) }
func (s AbyssWarlock) KillDuriel() error   { return s.boss(npc.Duriel) }
func (s AbyssWarlock) KillMephisto() error { return s.boss(npc.Mephisto) }
func (s AbyssWarlock) KillPindle() error {
	return s.byName(npc.DefiledWarrior, data.MonsterTypeSuperUnique)
}
func (s AbyssWarlock) KillNihlathak() error {
	return s.byName(npc.Nihlathak, data.MonsterTypeSuperUnique)
}
func (s AbyssWarlock) KillCouncil() error      { return s.killCouncil(s.KillMonsterSequence) }
func (s AbyssWarlock) KillDiablo() error       { return s.boss(npc.Diablo) }
func (s AbyssWarlock) KillIzual() error        { return s.boss(npc.Izual) }
func (s AbyssWarlock) KillBaal() error         { return s.boss(npc.BaalCrab) }
func (s AbyssWarlock) KillUberIzual() error    { return s.boss(npc.UberIzual) }
func (s AbyssWarlock) KillUberDuriel() error   { return s.boss(npc.UberDuriel) }
func (s AbyssWarlock) KillLilith() error       { return s.boss(npc.Lilith) }
func (s AbyssWarlock) KillUberMephisto() error { return s.boss(npc.UberMephisto) }
func (s AbyssWarlock) KillUberDiablo() error   { return s.boss(npc.UberDiablo) }
func (s AbyssWarlock) KillUberBaal() error     { return s.boss(npc.UberBaal) }

// ---------------------------------------------------------------- Blades

// BladesWarlock fights in melee range behind summoned blades, warping out
// when life gets low.
type BladesWarlock struct{ warlockCore }

var lastBladeSummon time.Time

func (s BladesWarlock) CheckKeyBindings() []skill.ID {
	var missing []skill.ID
	for _, id := range []skill.ID{skill.BladeFury, skill.TomeOfTownPortal} {
		if _, ok := s.Data.KeyBindings.KeyBindingForSkill(id); !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

func (s BladesWarlock) BuffSkills() []skill.ID {
	if _, ok := s.Data.KeyBindings.KeyBindingForSkill(skill.HexSiphon); ok {
		return []skill.ID{skill.HexSiphon}
	}
	return nil
}

func (s BladesWarlock) PreCTABuffSkills() []skill.ID { return nil }

func (s BladesWarlock) ShouldIgnoreMonster(data.Monster) bool { return false }

// --- Bind Demon (ported from 's Blades Warlock) ---
//
// The Warlock binds a demon to steal its aura; Consume sacrifices the bound
// demon. With the bindDemonFanaticism option it rerolls (at Bind Demon 20+)
// until the bound demon radiates Fanaticism. Opt-in and bounded (cooldown +
// bound-state check) so it never loops and is inert unless Bind Demon is bound
// to a key.
const (
	bindDemonRange    = 25
	bindDemonCooldown = 5 * time.Second
	bindDemonMinLevel = 20 // "reroll at Bind Demon 20+"
)

var lastBindAttempt time.Time

// boundDemon returns the Warlock's currently bound demon (a pet), if any.
func (s BladesWarlock) boundDemon() (data.Monster, bool) {
	for _, m := range s.Data.Monsters {
		if m.IsPet() {
			return m, true
		}
	}
	return data.Monster{}, false
}

// radiatesFanaticism reports whether the bound demon gives us Fanaticism.
func (s BladesWarlock) radiatesFanaticism() bool {
	return s.Data.PlayerUnit.States.HasState(state.Fanaticism)
}

// maintainBindDemon keeps a demon bound for its aura, rerolling toward
// Fanaticism when the option is on. Cooldown-gated; a no-op without the skill.
func (s BladesWarlock) maintainBindDemon() {
	if !s.has(skill.BindDemon) {
		return
	}
	if _, ok := s.Data.KeyBindings.KeyBindingForSkill(skill.BindDemon); !ok {
		return
	}
	wantFanaticism := s.Data.CharacterCfg.Character.BindDemonFanaticism &&
		s.Data.PlayerUnit.Skills[skill.BindDemon].Level >= bindDemonMinLevel

	_, haveBound := s.boundDemon()
	if haveBound && (!wantFanaticism || s.radiatesFanaticism()) {
		return // already have the aura we want
	}
	if time.Since(lastBindAttempt) < bindDemonCooldown {
		return
	}
	lastBindAttempt = time.Now()

	// Rerolling for Fanaticism: sacrifice the wrong-aura demon first.
	if haveBound && wantFanaticism && !s.radiatesFanaticism() {
		s.consumeBoundDemon()
	}
	s.tryBindStrongDemon(wantFanaticism)
}

// tryBindStrongDemon binds the best nearby enemy, preferring an elite and
// (when rerolling) one already showing the Fanaticism aura.
func (s BladesWarlock) tryBindStrongDemon(preferFanaticism bool) {
	best, bestScore := data.Monster{}, -1
	for _, m := range s.Data.Monsters.Enemies() {
		if m.Stats[stat.Life] <= 0 {
			continue
		}
		d := s.PathFinder.DistanceFromMe(m.Position)
		if d > bindDemonRange {
			continue
		}
		score := bindDemonRange - d
		if m.IsElite() {
			score += 50
		}
		if preferFanaticism && m.States.HasState(state.Fanaticism) {
			score += 1000
		}
		if score > bestScore {
			best, bestScore = m, score
		}
	}
	if bestScore < 0 {
		return
	}
	step.SecondaryAttack(skill.BindDemon, best.UnitID, 1, step.Distance(1, bindDemonRange))
	utils.Sleep(400)
}

// consumeBoundDemon sacrifices the currently bound demon.
func (s BladesWarlock) consumeBoundDemon() {
	if !s.has(skill.Consume) {
		return
	}
	if pet, ok := s.boundDemon(); ok {
		step.SecondaryAttack(skill.Consume, pet.UnitID, 1, step.Distance(1, 20))
		utils.Sleep(300)
	}
}

// ConsumeDemon sacrifices the bound demon on demand (e.g. emergency life),
// matching its ConsumeDemon() interface method. Reports whether it fired.
func (s BladesWarlock) ConsumeDemon() bool {
	if _, ok := s.boundDemon(); !ok {
		return false
	}
	s.consumeBoundDemon()
	return true
}

// summonBlades recasts Mirrored Blades on the target every few seconds.
func (s BladesWarlock) summonBlades(id data.UnitID) {
	if !s.has(skill.MirroredBlades) || time.Since(lastBladeSummon) < 4*time.Second || s.mana() < 10 {
		return
	}
	lastBladeSummon = time.Now()
	step.SecondaryAttack(skill.MirroredBlades, id, 1, step.Distance(1, 8))
}

// tryEmergencyBladeWarp warps away from the target when life is low.
func (s BladesWarlock) tryEmergencyBladeWarp(target data.Monster) bool {
	if s.lifePct() > bladesEmergencyPct || !s.canDash() {
		return false
	}
	pos, ok := action.FindSafePosition(target, 6, 10, 12, 20)
	if !ok {
		return false
	}
	kb, _ := s.Data.KeyBindings.KeyBindingForSkill(skill.BladeWarp)
	s.HID.PressKeyBinding(kb)
	utils.Sleep(50)
	x, y := s.PathFinder.GameCoordsToScreenCords(pos.X, pos.Y)
	s.HID.Click(game.RightButton, x, y)
	s.Logger.Info("Emergency Blade Warp", slog.Int("lifePct", s.lifePct()))
	return true
}

var lastLethargy, lastSigilDeath time.Time

// packAround counts living enemies within 8 of the target.
func (s BladesWarlock) packAround(target data.Monster) int {
	n := 0
	for _, m := range s.Data.Monsters.Enemies() {
		if m.UnitID != target.UnitID && pather.DistanceFromPoint(m.Position, target.Position) <= 8 {
			n++
		}
	}
	return n
}

// attack picks the skill: Sigil Lethargy on an
// elite (every 4 s, mana >= 4), Sigil Death into a pack of 3+ (every 6 s,
// mana >= 10), Mirrored Blades (mana >= 15), otherwise the melee attack.
// Reports whether an attack was made.
func (s BladesWarlock) attack(target data.Monster) bool {
	s.renewHexSiphon()
	s.maintainBindDemon()
	if s.lifePct() <= bladesEmergencyPct {
		s.ConsumeDemon() // sacrifice the bound demon for life in a pinch
	}
	mana, pack := s.mana(), s.packAround(target)
	var sk skill.ID
	switch {
	case s.has(skill.SigilLethargy) && target.IsElite() && time.Since(lastLethargy) >= 4*time.Second && mana >= 4:
		sk, lastLethargy = skill.SigilLethargy, time.Now()
	case s.has(skill.SigilDeath) && pack >= 3 && time.Since(lastSigilDeath) >= 6*time.Second && mana >= 10:
		sk, lastSigilDeath = skill.SigilDeath, time.Now()
	case s.has(skill.MirroredBlades) && mana >= 15:
		sk = skill.MirroredBlades
	}
	if sk != 0 {
		step.SecondaryAttack(sk, target.UnitID, 1, step.Distance(1, bladesMeleeMax))
		return true
	}
	if s.has(skill.BladeFury) && mana > 5 {
		step.SecondaryAttack(skill.BladeFury, target.UnitID, 2, step.Distance(1, bladesMeleeMax))
		return true
	}
	return step.PrimaryAttack(target.UnitID, 2, true, step.Distance(1, bladesMeleeMax)) == nil
}

// attackBoss adapts attack for killBossWith.
func (s BladesWarlock) attackBoss(id data.UnitID) {
	if m, ok := s.Data.Monsters.FindByID(id); ok {
		s.attack(m)
	}
}

// repositionMelee steps to a fresh spot next to the target when it stops
// taking damage (blocked by terrain or other monsters).
func (s BladesWarlock) repositionMelee(target data.Monster) {
	pos, ok := action.FindSafePosition(target, 2, 3, 1, bladesMeleeMax)
	if !ok {
		return
	}
	_ = step.MoveTo(pos, step.WithIgnoreMonsters(), step.WithDistanceToFinish(1))
}

// KillMonsterSequence: at most 40
// attacks per target, emergency Blade Warp first, reposition after 5 attacks
// without the target losing life, 50 ms between attacks.
func (s BladesWarlock) KillMonsterSequence(selector func(d game.Data) (data.UnitID, bool), skipOnImmunities []stat.Resist) error {
	attacks, previous := 0, data.UnitID(0)
	lastLife, stuck := -1, 0
	for {
		context.Get().PauseIfNotPriority()
		id, found := selector(*s.Data)
		if !found {
			return nil
		}
		if id != previous {
			attacks, lastLife, stuck = 0, -1, 0
		}
		if !s.preBattleChecks(id, skipOnImmunities) || attacks >= bladesMaxAttacks {
			return nil
		}
		monster, found := s.Data.Monsters.FindByID(id)
		if !found {
			return nil
		}
		life := monster.Stats[stat.Life]
		if life <= 0 {
			return nil
		}
		previous = id
		if s.tryEmergencyBladeWarp(monster) {
			continue
		}
		if s.attack(monster) {
			if lastLife >= 0 && life >= lastLife {
				stuck++
			} else {
				stuck = 0
			}
			lastLife = life
			if stuck >= 5 {
				stuck = 0
				s.repositionMelee(monster)
				continue
			}
		}
		time.Sleep(50 * time.Millisecond)
		attacks++
	}
}

func (s BladesWarlock) boss(id npc.ID) error { return s.killBossWith(id, 3*time.Minute, s.attackBoss) }
func (s BladesWarlock) byName(id npc.ID, t data.MonsterType) error {
	return s.killByName(s.KillMonsterSequence, id, t)
}
func (s BladesWarlock) KillCountess() error {
	return s.byName(npc.DarkStalker, data.MonsterTypeSuperUnique)
}
func (s BladesWarlock) KillAndariel() error { return s.boss(npc.Andariel) }
func (s BladesWarlock) KillSummoner() error { return s.byName(npc.Summoner, data.MonsterTypeUnique) }
func (s BladesWarlock) KillDuriel() error   { return s.boss(npc.Duriel) }
func (s BladesWarlock) KillMephisto() error { return s.boss(npc.Mephisto) }
func (s BladesWarlock) KillPindle() error {
	return s.byName(npc.DefiledWarrior, data.MonsterTypeSuperUnique)
}
func (s BladesWarlock) KillNihlathak() error {
	return s.byName(npc.Nihlathak, data.MonsterTypeSuperUnique)
}
func (s BladesWarlock) KillCouncil() error      { return s.killCouncil(s.KillMonsterSequence) }
func (s BladesWarlock) KillDiablo() error       { return s.boss(npc.Diablo) }
func (s BladesWarlock) KillIzual() error        { return s.boss(npc.Izual) }
func (s BladesWarlock) KillBaal() error         { return s.boss(npc.BaalCrab) }
func (s BladesWarlock) KillUberIzual() error    { return s.boss(npc.UberIzual) }
func (s BladesWarlock) KillUberDuriel() error   { return s.boss(npc.UberDuriel) }
func (s BladesWarlock) KillLilith() error       { return s.boss(npc.Lilith) }
func (s BladesWarlock) KillUberMephisto() error { return s.boss(npc.UberMephisto) }
func (s BladesWarlock) KillUberDiablo() error   { return s.boss(npc.UberDiablo) }
func (s BladesWarlock) KillUberBaal() error     { return s.boss(npc.UberBaal) }
