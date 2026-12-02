package step

import (
	"errors"
	"sync"
	"time"

	"d2rm.local/lilith/internal/context"
	"d2rm.local/lilith/internal/game"
	"d2rm.local/lilith/internal/ui"
	"d2rm.local/lilith/internal/utils"
	"github.com/hectorgimenez/d2go/pkg/data/item"
	"github.com/hectorgimenez/d2go/pkg/data/object"
	"github.com/hectorgimenez/d2go/pkg/data/skill"
	"github.com/hectorgimenez/d2go/pkg/data/stat"
)

var ErrPlayerDied = errors.New("player is dead")

func OpenPortal() error {
	ctx := context.Get()
	ctx.SetLastStep("OpenPortal")
	tpItem, tpItemFound := ctx.Data.Inventory.Find(item.TomeOfTownPortal, item.LocationInventory)

	// Portal cooldown: Prevent rapid portal creation during lag
	// Check last portal time to avoid spam during network delays
	if !ctx.LastPortalTick.IsZero() {
		timeSinceLastPortal := time.Since(ctx.LastPortalTick)
		minPortalCooldown := time.Duration(utils.PingMultiplier(utils.Critical, 1000)) * time.Millisecond
		if timeSinceLastPortal < minPortalCooldown {
			remainingCooldown := minPortalCooldown - timeSinceLastPortal
			ctx.Logger.Debug("Portal cooldown active, waiting",
				"cooldownRemaining", remainingCooldown)
			time.Sleep(remainingCooldown)
		}
	}

	// Bounded: every attempt waits up to 1.5 s for the portal to appear.
	// After a failed hotkey cast it switches to right-clicking the tome in
	// the inventory, and it gives up after 6 attempts so the caller can end
	// the game instead of standing still until the character dies.
	const maxAttempts = 6
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Data.PlayerUnit.IsDead() && !ctx.Data.PlayerUnit.Area.IsTown() {
			return ErrPlayerDied
		}
		ctx.PauseIfNotPriority()
		if _, found := ctx.Data.Objects.FindOne(object.TownPortal); found {
			ctx.LastPortalTick = time.Now()
			return nil
		}

		if tpItemFound {
			if qty, ok := tpItem.FindStat(stat.Quantity, 0); !ok || qty.Value == 0 {
				ctx.Logger.Warn("Town Portal Tome is empty, checking for loose scrolls")
				tpItemFound = false
			}
		}
		if !tpItemFound {
			tpItem, tpItemFound = ctx.Data.Inventory.Find(item.ScrollOfTownPortal, item.LocationInventory)
		}
		if !tpItemFound {
			return errors.New("no tp item, can't open portal")
		}

		kb, hasKB := ctx.Data.KeyBindings.KeyBindingForSkill(skill.TomeOfTownPortal)
		useKB := hasKB && tpItem.Name == item.TomeOfTownPortal && attempt == 1 && !tomeHotkeyFailed(ctx)
		if useKB {
			ctx.Logger.Debug("Opening town portal with the tome hotkey", "attempt", attempt)
			ctx.HID.PressKeyBinding(kb)
			utils.PingSleep(utils.Medium, 250) // Medium operation: Wait for tome activation
			// The binding can put the tome on either hand: cast with the
			// button of the hand that now holds it.
			ctx.RefreshGameData()
			button := game.RightButton
			if ctx.Data.PlayerUnit.LeftSkill == skill.TomeOfTownPortal && ctx.Data.PlayerUnit.RightSkill != skill.TomeOfTownPortal {
				button = game.LeftButton
			}
			ctx.HID.Click(button, 300, 300)
		} else {
			ctx.Logger.Debug("Opening town portal from the inventory", "attempt", attempt, "item", tpItem.Name, "hotkeyBound", hasKB)
			// Open the inventory only when it is closed: pressing the key
			// while it is open closes it, and the click then lands in the
			// world instead of on the tome.
			ctx.RefreshGameData()
			if !ctx.Data.OpenMenus.Inventory {
				ctx.HID.PressKeyBinding(ctx.Data.KeyBindings.Inventory)
				openBy := time.Now().Add(1 * time.Second)
				for time.Now().Before(openBy) {
					utils.PingSleep(utils.Light, 100)
					ctx.RefreshGameData()
					if ctx.Data.OpenMenus.Inventory {
						break
					}
				}
			}
			if ctx.Data.OpenMenus.Inventory {
				if t, ok := ctx.Data.Inventory.FindByID(tpItem.UnitID); ok {
					tpItem = t
				}
				screenPos := ui.GetScreenCoordsForItem(tpItem)
				ctx.HID.Click(game.RightButton, screenPos.X, screenPos.Y)
			} else {
				ctx.Logger.Debug("Inventory did not open for the town portal", "attempt", attempt)
			}
			CloseAllMenus()
		}

		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if _, found := ctx.Data.Objects.FindOne(object.TownPortal); found {
				ctx.LastPortalTick = time.Now()
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		if useKB {
			// The hotkey did not open a portal: skip it for the rest of this
			// game (it is retried in the next game) and use the inventory tome.
			markTomeHotkeyFailed(ctx)
		}
	}
	ctx.Logger.Warn("Town portal did not open", "attempts", maxAttempts,
		"tomeHotkeyBound", func() bool { _, ok := ctx.Data.KeyBindings.KeyBindingForSkill(skill.TomeOfTownPortal); return ok }())
	return errors.New("town portal did not open after 6 attempts")
}

// Per character: the game (CurrentGame pointer) in which the tome hotkey
// failed to open a portal. Retried once in each new game.
var (
	tomeHotkeyFailedMu sync.Mutex
	tomeHotkeyFailedIn = map[string]any{}
)

func tomeHotkeyFailed(ctx *context.Status) bool {
	tomeHotkeyFailedMu.Lock()
	defer tomeHotkeyFailedMu.Unlock()
	g, ok := tomeHotkeyFailedIn[ctx.Name]
	return ok && g == any(ctx.CurrentGame)
}

func markTomeHotkeyFailed(ctx *context.Status) {
	tomeHotkeyFailedMu.Lock()
	defer tomeHotkeyFailedMu.Unlock()
	tomeHotkeyFailedIn[ctx.Name] = any(ctx.CurrentGame)
}
