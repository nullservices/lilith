package town

import (
	"d2rm.local/lilith/internal/game"
	"github.com/hectorgimenez/d2go/pkg/data"
	"github.com/hectorgimenez/d2go/pkg/data/area"
	"github.com/hectorgimenez/d2go/pkg/data/npc"
	"github.com/hectorgimenez/d2go/pkg/data/object"
)

type A1 struct {
}

func (a A1) GamblingNPC() npc.ID {
	return npc.Gheed
}

func (a A1) HealNPC() npc.ID {
	return npc.Akara
}

func (a A1) MercContractorNPC() npc.ID {
	return npc.Kashya
}

func (a A1) RefillNPC() npc.ID {
	return npc.Akara
}

func (a A1) RepairNPC() npc.ID {
	return npc.Charsi
}

func (a A1) IdentifyNPC() npc.ID {
	return npc.DeckardCain5
}

func (a A1) TPWaitingArea(d game.Data) data.Position {
	rogueBonfire, found := d.Objects.FindOne(object.RogueBonfire)
	if found {
		return data.Position{
			X: rogueBonfire.Position.X + 10,
			Y: rogueBonfire.Position.Y + 10,
		}
	}

	// Fallbacks: Kashya's position, then wherever the player stands (the
	// bonfire and NPC lists can be empty right after a portal transition).
	if kashya, ok := d.NPCs.FindOne(npc.Kashya); ok && len(kashya.Positions) > 0 {
		return kashya.Positions[0]
	}
	return d.PlayerUnit.Position
}

func (a A1) TownArea() area.ID {
	return area.RogueEncampment
}
