// Package itemlog records item lifecycle steps (picked up, identified, kept,
// stashed, sold, missed, dropped) for the drop history.
package itemlog

import (
	"sync"

	"github.com/google/uuid"
	"github.com/hectorgimenez/d2go/pkg/data"

	"d2rm.local/lilith/internal/context"
	"d2rm.local/lilith/internal/event"
	"d2rm.local/lilith/internal/history"
)

// Per-game bookkeeping for the drop history: a stable game id and the
// (unit, outcome) pairs already recorded, so a repeated scan or retry does not
// log the same step twice.
var outcomeState = struct {
	sync.Mutex
	game   *context.CurrentGameHelper
	gameID string
	seen   map[outcomeKey]struct{}
}{}

type outcomeKey struct {
	unit    data.UnitID
	outcome string
}

// GameID returns the id the drop history uses for the running game.
func GameID() string {
	ctx := context.Get()
	outcomeState.Lock()
	defer outcomeState.Unlock()
	// Event handlers call this from the listener goroutine, which has no bot
	// context: keep the id of the game the bot recorded last.
	if ctx != nil && ctx.CurrentGame != nil {
		syncOutcomeGame(ctx)
	}
	return outcomeState.gameID
}

func syncOutcomeGame(ctx *context.Status) {
	if outcomeState.game != ctx.CurrentGame || outcomeState.gameID == "" {
		outcomeState.game = ctx.CurrentGame
		outcomeState.gameID = uuid.NewString()
		outcomeState.seen = map[outcomeKey]struct{}{}
	}
}

// Record emits one lifecycle step (picked_up, sold, ...) for an item.
func Record(i data.Item, outcome, reason string) {
	ctx := context.Get()
	if ctx == nil || ctx.CurrentGame == nil {
		return
	}
	outcomeState.Lock()
	syncOutcomeGame(ctx)
	k := outcomeKey{unit: i.UnitID, outcome: outcome}
	if _, dup := outcomeState.seen[k]; dup {
		outcomeState.Unlock()
		return
	}
	outcomeState.seen[k] = struct{}{}
	gameID := outcomeState.gameID
	outcomeState.Unlock()

	if outcome == event.ItemPickedUp {
		history.Default().AddItem(ctx.Name, string(i.Desc().Name), i.Quality.ToString())
	}
	event.Send(event.ItemOutcome(event.Text(ctx.Name, ""), data.Drop{Item: i}, outcome, reason, gameID))
}
