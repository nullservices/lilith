package run

import (
	"errors"
	"time"

	"github.com/hectorgimenez/d2go/pkg/data"

	"d2rm.local/lilith/internal/action"
	"d2rm.local/lilith/internal/context"
	"d2rm.local/lilith/internal/pather"
	"d2rm.local/lilith/internal/town"
	"d2rm.local/lilith/internal/utils"
)

// CompanionFollower is the run of a companion that does not farm its own
// routes. In "follower" mode it waits in the leader's town and enters the
// leader's portal, then fights where it lands. In "follow" mode
// (companion.followLeader) it stays next to the leader: it takes the
// leader's portals in any act, walks to the leader inside an area and
// fights the monsters around it. The run ends when the leader leaves the
// game, so the supervisor can join the leader's next game.
type CompanionFollower struct {
	ctx *context.Status
}

func NewCompanionFollower() *CompanionFollower {
	return &CompanionFollower{ctx: context.Get()}
}

func (c CompanionFollower) Name() string {
	return "CompanionFollower"
}

func (c CompanionFollower) CheckConditions(*RunParameters) SequencerResult {
	return SequencerOk
}

// SkipTownRoutines: the follower must not wander off to shop while the
// leader opens its portal.
func (c CompanionFollower) SkipTownRoutines() bool { return true }

const (
	followDistance     = 8                // stay this close to the leader
	fightRadius        = 15               // clear monsters this close
	leaderGoneTimeout  = 30 * time.Second // leader left the game
	portalSearchPeriod = time.Second
)

func (c CompanionFollower) Run(*RunParameters) error {
	leader := c.ctx.CharacterCfg.Companion.LeaderName
	if leader == "" {
		return errors.New("companion: no leader set (character settings → Companion → Leader)")
	}
	follow := c.ctx.CharacterCfg.Companion.FollowLeader
	c.ctx.Logger.Info("Companion follower started", "leader", leader, "followLeader", follow)

	lastSeen := time.Now()
	for {
		c.ctx.PauseIfNotPriority()
		c.ctx.RefreshGameData()

		rm, found := c.ctx.Data.Roster.FindByName(leader)
		if !found {
			if time.Since(lastSeen) > leaderGoneTimeout {
				c.ctx.Logger.Info("Leader left the game, ending companion run", "leader", leader)
				return nil
			}
			utils.Sleep(500)
			continue
		}
		lastSeen = time.Now()
		me := c.ctx.Data.PlayerUnit

		switch {
		case me.Area.IsTown():
			// Leader in another act's town: travel there by waypoint.
			if rm.Area.IsTown() && rm.Area != me.Area {
				if err := action.WayPoint(rm.Area); err != nil {
					c.ctx.Logger.Debug("Companion: waypoint to leader's town failed", "error", err)
				}
				continue
			}
			// Leader out in the field: take its portal.
			if !rm.Area.IsTown() {
				if c.enterLeaderPortal(leader) {
					action.BuffIfRequired()
					continue
				}
			}
			// Nothing to do yet: wait at the portal spot (follow mode
			// stands next to the leader while it shops).
			if follow && rm.Area == me.Area && pather.DistanceFromPoint(me.Position, rm.Position) > followDistance {
				_ = action.MoveToCoords(rm.Position)
			} else if !follow {
				c.waitAtPortalSpot()
			}
			utils.Sleep(int(portalSearchPeriod.Milliseconds()))

		case rm.Area.IsTown():
			// Leader went back to town: follow it home.
			if err := action.ReturnTown(); err != nil {
				c.ctx.Logger.Debug("Companion: return to town failed", "error", err)
			}

		case rm.Area != me.Area:
			// Leader moved on to another area while we are out: regroup in
			// town, then take its next portal.
			if follow {
				if err := action.ReturnTown(); err != nil {
					c.ctx.Logger.Debug("Companion: return to town failed", "error", err)
				}
			} else {
				c.fight()
			}

		default:
			c.fight()
			if follow && pather.DistanceFromPoint(me.Position, rm.Position) > followDistance {
				_ = action.MoveToCoords(rm.Position)
			}
		}
		utils.Sleep(250)
	}
}

// enterLeaderPortal takes a town portal opened by the leader.
func (c CompanionFollower) enterLeaderPortal(leader string) bool {
	for _, o := range c.ctx.Data.Objects {
		if !o.IsPortal() || o.Owner != leader {
			continue
		}
		start := c.ctx.Data.PlayerUnit.Area
		err := action.InteractObject(o, func() bool {
			return c.ctx.Data.PlayerUnit.Area != start && !c.ctx.Data.PlayerUnit.Area.IsTown()
		})
		if err != nil {
			c.ctx.Logger.Debug("Companion: entering leader's portal failed", "error", err)
			return false
		}
		c.ctx.Logger.Info("Entered the leader's portal", "area", c.ctx.Data.PlayerUnit.Area.Area().Name)
		return true
	}
	return false
}

func (c CompanionFollower) waitAtPortalSpot() {
	t := town.GetTownByArea(c.ctx.Data.PlayerUnit.Area)
	if t == nil {
		return
	}
	spot := t.TPWaitingArea(*c.ctx.Data)
	if pather.DistanceFromPoint(c.ctx.Data.PlayerUnit.Position, spot) > 5 {
		_ = action.MoveToCoords(spot)
	}
}

func (c CompanionFollower) fight() {
	if c.ctx.Data.PlayerUnit.Area.IsTown() {
		return
	}
	_ = action.ClearAreaAroundPlayer(fightRadius, data.MonsterAnyFilter())
}
