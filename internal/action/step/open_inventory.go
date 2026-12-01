package step

import (
	"errors"

	"d2rm.local/lilith/internal/context"
	"d2rm.local/lilith/internal/utils"
)

func OpenInventory() error {
	ctx := context.Get()
	ctx.SetLastStep("OpenInventory")

	// The key toggles the inventory, and the open flag can take longer than
	// a fraction of a second to show up. Pressing again before it does closes
	// the inventory that just opened, so press once and wait up to 1 s.
	ctx.RefreshGameData()
	for attempt := 0; attempt < 4 && !ctx.Data.OpenMenus.Inventory; attempt++ {
		ctx.PauseIfNotPriority()
		ctx.HID.PressKeyBinding(ctx.Data.KeyBindings.Inventory)
		for waited := 0; waited < 1000; waited += 100 {
			utils.Sleep(100)
			ctx.RefreshGameData()
			if ctx.Data.OpenMenus.Inventory {
				return nil
			}
		}
	}
	if ctx.Data.OpenMenus.Inventory {
		return nil
	}
	return errors.New("failed opening inventory")
}
