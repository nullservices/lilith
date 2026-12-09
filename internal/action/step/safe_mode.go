package step

import (
	"math"
	"sync"
	"time"

	"d2rm.local/lilith/internal/context"
	"github.com/hectorgimenez/d2go/pkg/data"
)

const (
	// Enemies within this range count as being right on top of us.
	safeModeDangerRange = 15
	// How far away from the threat we try to hop.
	safeModeHopDistance = 30
	// Never hop more than once per this interval, so Safe Mode can never
	// enter a hop-loop. If health keeps falling the normal chicken floor
	// (health.chickenAt) still fires and ends the game as before.
	safeModeCooldown = 3 * time.Second
	// When no explicit threshold is set, hop this far above the chicken floor.
	safeModeDefaultMargin = 20
)

var (
	safeModeMu     sync.Mutex
	safeModeLastAt time.Time
)

// SafeModeHop is lilith's chicken-alternative. When health drops into the
// danger band (at/below the safe-mode threshold but still above the chicken
// floor) and enemies are right on top of us, it hops to a nearby safe tile and
// lets the health manager top us back up, instead of standing in the hit and
// riding health down to a full chicken (which ends the game).
//
// Opt-in via character.safeMode. It is bounded by a cooldown so it can never
// loop, and it only ever acts inside the band above chickenAt — a genuine
// chicken still happens below the floor.
func SafeModeHop() {
	ctx := context.Get()
	if !ctx.CharacterCfg.Character.SafeMode {
		return
	}
	if ctx.Data.PlayerUnit.Area.IsTown() {
		return
	}

	hp := ctx.Data.PlayerUnit.HPPercent()
	chickenAt := ctx.CharacterCfg.Health.ChickenAt
	safeAt := ctx.CharacterCfg.Character.SafeModeAt
	if safeAt <= 0 {
		safeAt = chickenAt + safeModeDefaultMargin
	}
	// Only act inside the danger band. Below the floor, let the real chicken
	// fire; above the band there is no danger to escape.
	if hp > safeAt || hp <= chickenAt {
		return
	}

	safeModeMu.Lock()
	onCooldown := time.Since(safeModeLastAt) < safeModeCooldown
	safeModeMu.Unlock()
	if onCooldown {
		return
	}

	// Find the closest enemy; only hop if something is dangerously close.
	nearestDist := math.MaxInt
	var threat data.Position
	for _, m := range ctx.Data.Monsters.Enemies() {
		d := ctx.PathFinder.DistanceFromMe(m.Position)
		if d < nearestDist {
			nearestDist = d
			threat = m.Position
		}
	}
	if nearestDist > safeModeDangerRange {
		return
	}

	spot, found := findSafeHopSpot(ctx, threat, safeModeHopDistance)
	if !found {
		ctx.Logger.Debug("Safe mode: no spot to hop to")
		return
	}

	safeModeMu.Lock()
	safeModeLastAt = time.Now()
	safeModeMu.Unlock()

	ctx.Logger.Info("Safe mode: escape hop", "hp", hp, "toX", spot.X, "toY", spot.Y)
	if err := MoveTo(spot, WithIgnoreMonsters()); err != nil {
		ctx.Logger.Debug("Safe mode: hop failed", "error", err.Error())
	}
}

// findSafeHopSpot picks a walkable tile away from the threat. It mirrors the
// direction logic of action.FindSafePosition but lives here so step does not
// import action (which would be an import cycle: action -> step).
func findSafeHopSpot(ctx *context.Status, threat data.Position, dist int) (data.Position, bool) {
	playerPos := ctx.Data.PlayerUnit.Position
	vx := playerPos.X - threat.X
	vy := playerPos.Y - threat.Y
	length := math.Sqrt(float64(vx*vx + vy*vy))

	bestAway := -1
	var best data.Position

	consider := func(p data.Position) {
		if !ctx.Data.AreaData.IsWalkable(p) {
			return
		}
		dx := p.X - threat.X
		dy := p.Y - threat.Y
		away := dx*dx + dy*dy
		if away > bestAway {
			bestAway = away
			best = p
		}
	}

	// Primary: a patch of tiles straight away from the threat.
	if length > 0 {
		nx := int(float64(vx) / length * float64(dist))
		ny := int(float64(vy) / length * float64(dist))
		for ox := -3; ox <= 3; ox++ {
			for oy := -3; oy <= 3; oy++ {
				consider(data.Position{X: playerPos.X + nx + ox, Y: playerPos.Y + ny + oy})
			}
		}
	}
	// Fallback: a ring around the player (covers the case where "straight
	// away" is into a wall).
	for angle := 0; angle < 360; angle += 15 {
		r := float64(angle) * math.Pi / 180
		consider(data.Position{
			X: playerPos.X + int(math.Cos(r)*float64(dist)),
			Y: playerPos.Y + int(math.Sin(r)*float64(dist)),
		})
	}

	if bestAway < 0 {
		return data.Position{}, false
	}
	return best, true
}
