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
	autoFollowAlone    = 60 * time.Second // alone in town this long -> rejoin
)

func (c CompanionFollower) Run(*RunParameters) error {
	if c.ctx.CharacterCfg.Companion.AutoFollow {
		return c.runAutoFollow()
	}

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

// runAutoFollow is the public-follow loop: no named leader. It adopts the
// game it is in (so the menu flow can join the host's next numbered game),
// takes any player's event portal, and clears where it lands until the game
// ends or it is left alone in town.
func (c CompanionFollower) runAutoFollow() error {
	owner := c.ctx.CharacterCfg.Companion.FollowOwner // "" = anyone's portal
	c.adoptCurrentGame()
	c.ctx.Logger.Info("Auto-follow started", "game", c.ctx.Data.Game.LastGameName, "owner", owner)

	aloneSince := time.Now()
	for {
		c.ctx.PauseIfNotPriority()
		if !c.ctx.Manager.InGame() {
			c.ctx.Logger.Info("Auto-follow: game ended, will join the host's next game")
			return nil
		}
		c.ctx.RefreshGameData()
		me := c.ctx.Data.PlayerUnit

		if me.Area.IsTown() {
			if c.enterEventPortal(owner) {
				action.BuffIfRequired()
				aloneSince = time.Now()
				continue
			}
			c.waitAtPortalSpot()
			// Host likely left: no portal and nobody else here for a while.
			if len(c.ctx.Data.Roster) <= 1 {
				if time.Since(aloneSince) > autoFollowAlone {
					c.ctx.Logger.Info("Auto-follow: alone in town with no portal, leaving to rejoin")
					return nil
				}
			} else {
				aloneSince = time.Now()
			}
			utils.Sleep(int(portalSearchPeriod.Milliseconds()))
			continue
		}

		// In the event area: keep clearing around us (handles throne waves /
		// chaos). The game ending drops us to the menu and ends the run.
		aloneSince = time.Now()
		c.fight()
		utils.Sleep(250)
	}
}

// adoptCurrentGame reads the game name from memory and stores the host's next
// numbered game for the menu flow. A name with no trailing number clears the
// base, so the menu flow waits for a manual join instead of guessing.
func (c CompanionFollower) adoptCurrentGame() {
	name := c.ctx.Data.Game.LastGameName
	base, num, width := SplitGameNumber(name)
	if name == "" || num < 0 {
		c.ctx.CurrentGame.FollowBase = ""
		return
	}
	c.ctx.CurrentGame.FollowBase = base
	c.ctx.CurrentGame.FollowNextNum = num + 1
	c.ctx.CurrentGame.FollowNumWidth = width
	c.ctx.CurrentGame.FollowJoinFails = 0
	c.ctx.Logger.Info("Auto-follow adopted game", "name", name,
		"next", FormatGameNumber(base, num+1, width))
}

// enterEventPortal takes a town portal. owner "" means any player's; otherwise
// only that player's portal is taken.
func (c CompanionFollower) enterEventPortal(owner string) bool {
	for _, o := range c.ctx.Data.Objects {
		if !o.IsPortal() {
			continue
		}
		if owner != "" && o.Owner != owner {
			continue
		}
		start := c.ctx.Data.PlayerUnit.Area
		err := action.InteractObject(o, func() bool {
			return c.ctx.Data.PlayerUnit.Area != start && !c.ctx.Data.PlayerUnit.Area.IsTown()
		})
		if err != nil {
			c.ctx.Logger.Debug("Auto-follow: entering portal failed", "error", err)
			return false
		}
		c.ctx.Logger.Info("Auto-follow entered a portal", "area", c.ctx.Data.PlayerUnit.Area.Area().Name, "owner", o.Owner)
		return true
	}
	return false
}
