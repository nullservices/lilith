package step

import (
	"d2rm.local/lilith/internal/context"
	"github.com/hectorgimenez/d2go/pkg/data/skill"
)

func SetSkill(id skill.ID) {
	ctx := context.Get()
	ctx.SetLastStep("SetSkill")

	if kb, found := ctx.Data.KeyBindings.KeyBindingForSkill(id); found {
		if ctx.Data.PlayerUnit.RightSkill != id {
			ctx.HID.PressKeyBinding(kb)
		}
	}
}
