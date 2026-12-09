package action

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"time"

	"d2rm.local/lilith/internal/action/step"
	"d2rm.local/lilith/internal/context"
	"d2rm.local/lilith/internal/event"
	"d2rm.local/lilith/internal/itemlog"
	"d2rm.local/lilith/internal/utils"
	"github.com/hectorgimenez/d2go/pkg/data"
	"github.com/hectorgimenez/d2go/pkg/data/area"
	"github.com/hectorgimenez/d2go/pkg/data/item"
	"github.com/hectorgimenez/d2go/pkg/data/quest"
	"github.com/hectorgimenez/d2go/pkg/data/stat"
)

func itemFitsInventory(i data.Item) bool {
	invMatrix := context.Get().Data.Inventory.Matrix()

	for y := 0; y <= len(invMatrix)-i.Desc().InventoryHeight; y++ {
		for x := 0; x <= len(invMatrix[0])-i.Desc().InventoryWidth; x++ {
			freeSpace := true
			for dy := 0; dy < i.Desc().InventoryHeight; dy++ {
				for dx := 0; dx < i.Desc().InventoryWidth; dx++ {
					if invMatrix[y+dy][x+dx] {
						freeSpace = false
						break
					}
				}
				if !freeSpace {
					break
				}
			}

			if freeSpace {
				return true
			}
		}
	}

	return false
}

func itemNeedsInventorySpace(i data.Item) bool {
	// Gold does not occupy grid slots.
	if i.Name == "Gold" {
		return false
	}
	// Potions go to the belt when it has room for that type; otherwise the
	// game puts them in the inventory, which then needs a free cell.
	if i.IsPotion() {
		return !beltHasRoomFor(i)
	}
	return true
}

func beltHasRoomFor(i data.Item) bool {
	ctx := context.Get()
	switch {
	case i.IsHealingPotion():
		return ctx.BeltManager.GetMissingCount(data.HealingPotion) > 0
	case i.IsManaPotion():
		return ctx.BeltManager.GetMissingCount(data.ManaPotion) > 0
	case i.IsRejuvPotion():
		return ctx.BeltManager.GetMissingCount(data.RejuvenationPotion) > 0
	}
	return false
}

// HasTPsAvailable checks if the player has at least one Town Portal in their tome.
func HasTPsAvailable() bool {
	ctx := context.Get()

	// Check for Tome of Town Portal
	portalTome, found := ctx.Data.Inventory.Find(item.TomeOfTownPortal, item.LocationInventory)
	if !found {
		_, foundScroll := ctx.Data.Inventory.Find(item.ScrollOfTownPortal)
		if foundScroll {
			return true
		}
		return false // No portal tome found at all
	}

	qty, found := portalTome.FindStat(stat.Quantity, 0)
	// Return true only if the quantity stat was found and the value is greater than 0
	return found && qty.Value > 0
}

func ItemPickup(maxDistance int) error {
	ctx := context.Get()
	ctx.SetLastAction("ItemPickup")

	const maxRetries = 5                                        // Base retries for various issues
	const maxItemTooFarAttempts = 5                             // Additional retries specifically for "item too far"
	const totalMaxAttempts = maxRetries + maxItemTooFarAttempts // Combined total attempts
	const debugPickit = false

	// If we're already picking items, skip it
	if ctx.CurrentGame.IsPickingItems {
		return nil
	}

	// Lock items pickup from other sources during the execution of the function
	ctx.SetPickingItems(true)
	defer func() {
		ctx.SetPickingItems(false)
	}()

	// Track how many times we tried to "clean inventory in town" for a specific ground UnitID
	// to avoid infinite town-loops when an item will never fit due to charm layout, etc.
	if ctx.CurrentGame.PickupTownTrips == nil {
		ctx.CurrentGame.PickupTownTrips = map[data.UnitID]int{}
	}
	townCleanupByUnitID := ctx.CurrentGame.PickupTownTrips // per game, not per pickup pass
	consecutiveNoFitTownTrips := 0

outer:
	for {
		ctx.PauseIfNotPriority()

		// Inventory state can drift while moving/clearing. Refresh before deciding what "fits".
		ctx.RefreshInventory()

		itemsToPickup := GetItemsToPickup(maxDistance)
		// A potion with no belt room and no inventory cell is simply skipped:
		// clicking it does nothing, and it is never worth a town trip.
		kept := itemsToPickup[:0]
		for _, i := range itemsToPickup {
			if i.IsPotion() && itemNeedsInventorySpace(i) && !itemFitsInventory(i) {
				continue
			}
			kept = append(kept, i)
		}
		itemsToPickup = kept
		if len(itemsToPickup) == 0 {
			return nil
		}

		var itemToPickup data.Item
		for _, i := range itemsToPickup {
			// Prefer items that we can actually place.
			if !itemNeedsInventorySpace(i) || itemFitsInventory(i) {
				itemToPickup = i
				break
			}
		}

		// Nothing fit. Before a town trip or giving up, try to make room by
		// dropping surplus inventory potions for the most valuable wanted item.
		if itemToPickup.UnitID == 0 {
			for _, i := range itemsToPickup {
				if itemNeedsInventorySpace(i) && !itemFitsInventory(i) && !IsBlacklisted(i) {
					if freeInventorySpaceByDroppingPotions(i) {
						itemToPickup = i
					}
					break
				}
			}
		}

		if itemToPickup.UnitID == 0 {
			if debugPickit {
				ctx.Logger.Debug("No fitting items found for pickup after filtering.")
			}
			if HasTPsAvailable() {
				consecutiveNoFitTownTrips++
				if consecutiveNoFitTownTrips > 1 {
					// A town trip did not make room for these items: skip them for
					// the rest of the game. Without this, the next pickup check
					// started over and went to town again, forever.
					for _, i := range itemsToPickup {
						if itemNeedsInventorySpace(i) && !itemFitsInventory(i) && !IsBlacklisted(i) {
							ctx.CurrentGame.BlacklistedItems = append(ctx.CurrentGame.BlacklistedItems, i)
							ctx.Logger.Info("Skipping item that does not fit even after a town trip", "item", string(i.Name))
						}
					}
					ctx.Logger.Warn("No fitting items after a town cleanup; stopping pickup cycle to avoid loops.")
					return nil
				}

				if debugPickit {
					ctx.Logger.Debug("TPs available, returning to town to sell junk and stash items.")
				}
				if err := InRunReturnTownRoutine(); err != nil {
					ctx.Logger.Warn("Failed returning to town from ItemPickup", "error", err)
				}
				continue
			}

			ctx.Logger.Warn("Inventory is full and NO Town Portals found. Skipping return to town and continuing current run (no more item pickups this cycle).")
			return nil
		}

		consecutiveNoFitTownTrips = 0

		if debugPickit {
			ctx.Logger.Info(fmt.Sprintf(
				"Attempting to pickup item: %s [%d] at X:%d Y:%d",
				itemToPickup.Name,
				itemToPickup.Quality,
				itemToPickup.Position.X,
				itemToPickup.Position.Y,
			))
		}

		// Try to pick up the item with retries
		var lastError error
		attempt := 1
		itemTooFarRetryCount := 0     // Tracks retries specifically for "item too far"
		totalAttemptCounter := 0      // Overall attempts
		var consecutiveMoveErrors int // Track consecutive ErrCastingMoving errors
		pickedUp := false

		// A potion that does not go in after two tries has nowhere to go (its
		// belt column holds a different potion and the inventory is full);
		// it is never worth ten tries.
		maxAttempts := totalMaxAttempts
		if itemToPickup.IsPotion() {
			maxAttempts = 2
		}

		for totalAttemptCounter < maxAttempts {
			totalAttemptCounter++
			if debugPickit {
				ctx.Logger.Debug(fmt.Sprintf("Item Pickup: Starting attempt %d (total: %d)", attempt, totalAttemptCounter))
			}

			// If inventory changed and item no longer fits, do NOT grind attempts and then blacklist.
			// Instead: go to town (stash/sell), come back and retry.
			if itemNeedsInventorySpace(itemToPickup) {
				ctx.RefreshInventory()
				if !itemFitsInventory(itemToPickup) {
					if HasTPsAvailable() {
						townCleanupByUnitID[itemToPickup.UnitID]++
						if townCleanupByUnitID[itemToPickup.UnitID] <= 1 {
							ctx.Logger.Debug("Item doesn't fit in inventory right now; returning to town to stash/sell and retry.",
								slog.String("itemName", string(itemToPickup.Desc().Name)),
								slog.Int("unitID", int(itemToPickup.UnitID)),
							)
							if err := InRunReturnTownRoutine(); err != nil {
								ctx.Logger.Warn("Failed returning to town from ItemPickup", "error", err)
							}
							continue outer
						}
						// Already tried town once and it still doesn't fit: blacklist this ground instance to stop thrashing.
						lastError = fmt.Errorf("item does not fit in inventory even after town cleanup")
						break
					}
					ctx.Logger.Warn("Inventory full and NO Town Portals found. Skipping further item pickups this cycle.")
					return nil
				}
			}

			pickupStartTime := time.Now()

			// Clear monsters on each attempt
			if debugPickit {
				ctx.Logger.Debug(fmt.Sprintf("Item Pickup: Clearing area around item. Attempt %d", attempt))
			}
			ClearAreaAroundPlayer(4, data.MonsterAnyFilter())
			ClearAreaAroundPosition(itemToPickup.Position, 4, data.MonsterAnyFilter())
			if debugPickit {
				ctx.Logger.Debug(fmt.Sprintf("Item Pickup: Area cleared in %v. Attempt %d", time.Since(pickupStartTime), attempt))
			}

			// Calculate position to move to based on attempt number
			pickupPosition := itemToPickup.Position
			moveDistance := 3
			if attempt > 1 {
				switch attempt {
				case 2:
					pickupPosition = data.Position{X: itemToPickup.Position.X + moveDistance, Y: itemToPickup.Position.Y - 1}
				case 3:
					pickupPosition = data.Position{X: itemToPickup.Position.X - moveDistance, Y: itemToPickup.Position.Y + 1}
				case 4:
					pickupPosition = data.Position{X: itemToPickup.Position.X + moveDistance + 2, Y: itemToPickup.Position.Y - 3}
				case 5:
					MoveToCoords(ctx.PathFinder.BeyondPosition(ctx.Data.PlayerUnit.Position, itemToPickup.Position, 4), step.WithIgnoreItems())
				}
			}

			distance := ctx.PathFinder.DistanceFromMe(itemToPickup.Position)
			if distance >= 7 || attempt > 1 {
				distanceToFinish := max(4-attempt, 2)
				if debugPickit {
					ctx.Logger.Debug(fmt.Sprintf("Item Pickup: Moving to coordinates X:%d Y:%d (distance: %d, distToFinish: %d). Attempt %d", pickupPosition.X, pickupPosition.Y, distance, distanceToFinish, attempt))
				}
				if err := MoveToCoords(pickupPosition, step.WithDistanceToFinish(distanceToFinish), step.WithIgnoreItems()); err != nil {
					lastError = err
					continue
				}
				if debugPickit {
					ctx.Logger.Debug(fmt.Sprintf("Item Pickup: Move completed in %v. Attempt %d", time.Since(pickupStartTime), attempt))
				}
			}

			// Try to pick up the item
			pickupActionStartTime := time.Now()
			if debugPickit {
				ctx.Logger.Debug(fmt.Sprintf("Item Pickup: Initiating PickupItem action. Attempt %d", attempt))
			}

			err := step.PickupItem(itemToPickup, attempt)
			if err == nil {
				pickedUp = true
				dropStrayAmmo()
				lastError = nil
				if debugPickit {
					ctx.Logger.Info(fmt.Sprintf("Successfully picked up item: %s [%d] in %v. Total attempts: %d", itemToPickup.Name, itemToPickup.Quality, time.Since(pickupActionStartTime), totalAttemptCounter))
				}
				break
			}

			lastError = err
			if debugPickit {
				ctx.Logger.Warn(fmt.Sprintf("Item Pickup: Pickup attempt %d failed: %v", attempt, err), slog.String("itemName", string(itemToPickup.Name)))
			}

			// If the pickup failed and the item doesn't fit *right now*, don't blacklist it.
			// This is the exact scenario where we should go stash/sell and retry.
			if itemNeedsInventorySpace(itemToPickup) {
				ctx.RefreshInventory()
				if !itemFitsInventory(itemToPickup) {
					if HasTPsAvailable() {
						townCleanupByUnitID[itemToPickup.UnitID]++
						if townCleanupByUnitID[itemToPickup.UnitID] <= 1 {
							ctx.Logger.Debug("Pickup failed and item no longer fits; returning to town to stash/sell and retry.",
								slog.String("itemName", string(itemToPickup.Desc().Name)),
								slog.Int("unitID", int(itemToPickup.UnitID)),
							)
							if errTown := InRunReturnTownRoutine(); errTown != nil {
								ctx.Logger.Warn("Failed returning to town from ItemPickup", "error", errTown)
							}
							continue outer
						}
						lastError = fmt.Errorf("item does not fit in inventory even after town cleanup: %w", err)
						break
					}
					ctx.Logger.Warn("Inventory full and NO Town Portals found. Skipping further item pickups this cycle.")
					return nil
				}
			}

			// Movement-state handling
			if errors.Is(err, step.ErrCastingMoving) {
				consecutiveMoveErrors++
				if consecutiveMoveErrors > 3 {
					lastError = fmt.Errorf("failed to pick up item after multiple attempts due to movement state: %w", err)
					break
				}
				time.Sleep(time.Millisecond * time.Duration(utils.PingMultiplier(utils.Light, 100)))
				continue
			}

			if errors.Is(err, step.ErrMonsterAroundItem) {
				continue
			}

			// Item too far retry logic
			if errors.Is(err, step.ErrItemTooFar) {
				itemTooFarRetryCount++
				if debugPickit {
					ctx.Logger.Debug(fmt.Sprintf("Item Pickup: Item too far detected. ItemTooFar specific retry %d/%d.", itemTooFarRetryCount, maxItemTooFarAttempts))
				}
				if itemTooFarRetryCount < maxItemTooFarAttempts {
					ctx.PathFinder.RandomMovement()
					continue
				}
			}

			if errors.Is(err, step.ErrNoLOSToItem) {
				if debugPickit {
					ctx.Logger.Debug("Item Pickup: No line of sight to item, moving closer",
						slog.String("item", string(itemToPickup.Desc().Name)))
				}
				beyondPos := ctx.PathFinder.BeyondPosition(ctx.Data.PlayerUnit.Position, itemToPickup.Position, 2+attempt)
				if mvErr := MoveToCoords(beyondPos, step.WithIgnoreItems()); mvErr == nil {
					err = step.PickupItem(itemToPickup, attempt)
					if err == nil {
						pickedUp = true
						dropStrayAmmo()
						lastError = nil
						if debugPickit {
							ctx.Logger.Info(fmt.Sprintf("Successfully picked up item after LOS correction: %s [%d] in %v. Total attempts: %d", itemToPickup.Name, itemToPickup.Quality, time.Since(pickupActionStartTime), totalAttemptCounter))
						}
						break
					}
					lastError = err
				} else {
					lastError = mvErr
				}
			}

			attempt++
		}

		if pickedUp {
			itemlog.Record(itemToPickup, event.ItemPickedUp, "")
			continue
		}

		// Final guard: if it doesn't fit at the end, prefer a town cleanup over blacklisting.
		if lastError != nil && itemNeedsInventorySpace(itemToPickup) {
			ctx.RefreshInventory()
			if !itemFitsInventory(itemToPickup) {
				if HasTPsAvailable() {
					townCleanupByUnitID[itemToPickup.UnitID]++
					if townCleanupByUnitID[itemToPickup.UnitID] <= 1 {
						if err := InRunReturnTownRoutine(); err != nil {
							ctx.Logger.Warn("Failed returning to town from ItemPickup", "error", err)
						}
						continue
					}
					// Still doesn't fit after town: fall through to blacklist this UnitID.
				} else {
					return nil
				}
			}
		}

		// If all attempts failed, blacklist *this specific ground instance* (UnitID), not the whole base item ID.
		if totalAttemptCounter >= maxAttempts && lastError != nil {
			if !IsBlacklisted(itemToPickup) {
				ctx.CurrentGame.BlacklistedItems = append(ctx.CurrentGame.BlacklistedItems, itemToPickup)
			}
			if itemToPickup.IsPotion() {
				ctx.Logger.Debug("Skipping potion that does not fit", slog.String("itemName", string(itemToPickup.Desc().Name)))
				continue
			}

			// Screenshot with show items on
			ctx.HID.KeyDown(ctx.Data.KeyBindings.ShowItems)
			time.Sleep(time.Millisecond * time.Duration(utils.PingMultiplier(utils.Light, 200)))
			screenshot := ctx.GameReader.Screenshot()
			event.Send(event.ItemBlackListed(event.WithScreenshot(ctx.Name, fmt.Sprintf("Item %s [%s] BlackListed in Area:%s", itemToPickup.Name, itemToPickup.Quality.ToString(), ctx.Data.PlayerUnit.Area.Area().Name), screenshot), data.Drop{Item: itemToPickup}))
			ctx.HID.KeyUp(ctx.Data.KeyBindings.ShowItems)

			ctx.Logger.Warn(
				"Failed picking up item after all attempts, blacklisting it",
				slog.String("itemName", string(itemToPickup.Desc().Name)),
				slog.Int("unitID", int(itemToPickup.UnitID)),
				slog.String("lastError", lastError.Error()),
				slog.Int("totalAttempts", totalAttemptCounter),
			)
		}
	}
}

func GetItemsToPickup(maxDistance int) []data.Item {
	ctx := context.Get()
	ctx.SetLastAction("GetItemsToPickup")

	missingHealingPotions := ctx.BeltManager.GetMissingCount(data.HealingPotion) + ctx.Data.MissingPotionCountInInventory(data.HealingPotion)
	missingManaPotions := ctx.BeltManager.GetMissingCount(data.ManaPotion) + ctx.Data.MissingPotionCountInInventory(data.ManaPotion)
	missingRejuvenationPotions := ctx.BeltManager.GetMissingCount(data.RejuvenationPotion) + ctx.Data.MissingPotionCountInInventory(data.RejuvenationPotion)

	var itemsToPickup []data.Item
	_, isLevelingChar := ctx.Char.(context.LevelingCharacter)

	for _, itm := range ctx.Data.Inventory.ByLocation(item.LocationGround) {
		// Skip itempickup on party leveling Maggot Lair, is too narrow and causes characters to get stuck
		if isLevelingChar && itm.Name != "StaffOfKings" && (ctx.Data.PlayerUnit.Area == area.MaggotLairLevel1 ||
			ctx.Data.PlayerUnit.Area == area.MaggotLairLevel2 ||
			ctx.Data.PlayerUnit.Area == area.MaggotLairLevel3 ||
			ctx.Data.PlayerUnit.Area == area.ArcaneSanctuary) {
			continue
		}

		// Skip potion pickup for Berserker Barb in Travincal if configured
		if ctx.CharacterCfg.Character.Class == "berserker" &&
			ctx.CharacterCfg.Character.BerserkerBarb.SkipPotionPickupInTravincal &&
			ctx.Data.PlayerUnit.Area == area.Travincal &&
			itm.IsPotion() {
			continue
		}

		// Skip potion pickup for Warcry Barb in Travincal if configured
		if ctx.CharacterCfg.Character.Class == "warcry_barb" &&
			ctx.CharacterCfg.Character.WarcryBarb.SkipPotionPickupInTravincal &&
			ctx.Data.PlayerUnit.Area == area.Travincal &&
			itm.IsPotion() {
			continue
		}

		// Skip items that are outside pickup radius, this is useful when clearing big areas to prevent
		// character going back to pickup potions all the time after using them
		itemDistance := ctx.PathFinder.DistanceFromMe(itm.Position)
		if maxDistance > 0 && itemDistance > maxDistance && itm.IsPotion() {
			continue
		}

		if itm.IsPotion() {
			if (itm.IsHealingPotion() && missingHealingPotions > 0) ||
				(itm.IsManaPotion() && missingManaPotions > 0) ||
				(itm.IsRejuvPotion() && missingRejuvenationPotions > 0) {
				if shouldBePickedUp(itm) {
					itemsToPickup = append(itemsToPickup, itm)
					switch {
					case itm.IsHealingPotion():
						missingHealingPotions--
					case itm.IsManaPotion():
						missingManaPotions--
					case itm.IsRejuvPotion():
						missingRejuvenationPotions--
					}
				}
			}
		} else if shouldBePickedUp(itm) {
			itemsToPickup = append(itemsToPickup, itm)
		} else {
			itemlog.Record(itm, event.ItemMissed, event.ReasonNotSelected)
		}
	}

	// Remove blacklisted items from the list, we don't want to pick them up
	filteredItems := make([]data.Item, 0, len(itemsToPickup))
	for _, itm := range itemsToPickup {
		isBlacklisted := IsBlacklisted(itm)
		if !isBlacklisted {
			filteredItems = append(filteredItems, itm)
		} else {
			itemlog.Record(itm, event.ItemMissed, event.ReasonBlacklisted)
		}
	}

	// Runes are picked up before anything else.
	sort.SliceStable(filteredItems, func(a, b int) bool {
		return IsRune(filteredItems[a]) && !IsRune(filteredItems[b])
	})

	return filteredItems
}

// IsRune reports whether the item is a rune.
func IsRune(i data.Item) bool {
	return i.Type().IsType(item.TypeRune)
}

// IsGem reports whether the item is a gem (any grade, including skulls).
func IsGem(i data.Item) bool {
	switch i.Type().Code {
	case item.TypeAmethyst, item.TypeDiamond, item.TypeEmerald, item.TypeRuby,
		item.TypeSapphire, item.TypeTopaz, item.TypeSkull:
		return true
	}
	return false
}

func hasVisibleSkillBonuses(i data.Item) bool {
	if i.Quality > item.QualitySuperior {
		return false
	}
	for _, statData := range i.Stats {
		if statData.Value <= 0 {
			continue
		}
		switch statData.ID {
		case stat.SingleSkill, stat.AddClassSkills, stat.AddSkillTab, stat.AllSkills:
			return true
		}
	}
	return false
}

func isAmmoOrJavelin(i data.Item) bool {
	if i.Desc().Name == "Bolts" || i.Desc().Name == "Arrows" {
		return true
	}
	return i.Name == "Javelin"
}

func shouldAlwaysPickupForLeveling(i data.Item) bool {
	if i.Quality == item.QualityRare || i.Quality == item.QualitySet || i.Quality == item.QualityUnique {
		return true
	}
	if i.Quality != item.QualityMagic {
		return false
	}
	itmType := i.Type()
	return itmType.IsType(item.TypeRing) ||
		itmType.IsType(item.TypeAmulet) ||
		itmType.IsType(item.TypeJewel) ||
		itmType.IsType(item.TypeSmallCharm)
}

// isEquippableGear reports whether the item is a wearable piece (has body
// locations) — armor, weapon, helm, shield, gloves, belt, boots, jewelry,
// circlet. Used on the leveling route to loot every candidate upgrade.
func isEquippableGear(i data.Item) bool {
	return len(i.Desc().GetType().BodyLocs) > 0
}

// levelingLootMode returns the configured leveling loot breadth, defaulting to
// "smart".
func levelingLootMode() string {
	m := context.Get().CharacterCfg.Game.Leveling.LootMode
	if m == "" {
		return "smart"
	}
	return m
}

// classCanUse reports whether the item is NOT restricted to a different
// character class (e.g. a Sorceress skips Amazon javelins / Barbarian helms).
// Non-class-specific gear (armor, most weapons, helms, jewelry) always passes.
func classCanUse(i data.Item) bool {
	code := i.Desc().Type
	myClass := context.Get().Data.PlayerUnit.Class
	for class, codes := range classItems {
		if class != myClass && slices.Contains(codes, code) {
			return false
		}
	}
	return true
}

func shouldBePickedUp(i data.Item) bool {
	ctx := context.Get()
	ctx.SetLastAction("shouldBePickedUp")

	// Always pick up runewords, runes, gems and Wirt's Leg. Runes and gems
	// ignore pickit rules and quantity limits.
	if i.IsRuneword || i.Name == "WirtsLeg" || IsRune(i) || IsGem(i) {
		return true
	}

	// Pick up quest items if in a leveling or questing run.
	specialRuns := slices.Contains(ctx.CharacterCfg.Game.Runs, "quests") || slices.Contains(ctx.CharacterCfg.Game.Runs, "leveling") || slices.Contains(ctx.CharacterCfg.Game.Runs, "leveling_sequence")
	if specialRuns {
		questItem := false
		switch i.Name {
		case "Scroll of Inifuss", "ScrollOfInifuss", "KeyToTheCairnStones", "LamEsensTome", "HoradricCube", "HoradricMalus",
			"AmuletoftheViper", "StaffofKings", "HoradricStaff",
			"AJadeFigurine", "KhalimsEye", "KhalimsBrain", "KhalimsHeart", "KhalimsFlail", "HellforgeHammer", "TheGidbinn":
			questItem = true
		}
		if questItem {
			// Avoid repeated pickup attempts when the quest item is already owned.
			if _, found := ctx.Data.Inventory.Find(i.Name,
				item.LocationInventory,
				item.LocationStash,
				item.LocationSharedStash,
				item.LocationEquipped,
				item.LocationCube,
			); found {
				return false
			}
			switch i.Name {
			case "Scroll of Inifuss", "ScrollOfInifuss", "KeyToTheCairnStones":
				if ctx.Data.Quests[quest.Act1TheSearchForCain].Completed() {
					return false
				}
			case "HoradricMalus":
				if ctx.Data.Quests[quest.Act1ToolsOfTheTrade].Completed() {
					return false
				}
			case "StaffofKings", "AmuletoftheViper", "HoradricStaff":
				if ctx.Data.Quests[quest.Act2TheHoradricStaff].Completed() {
					return false
				}
			case "KhalimsEye", "KhalimsBrain", "KhalimsHeart", "KhalimsFlail":
				if ctx.Data.Quests[quest.Act3KhalimsWill].Completed() {
					return false
				}
			case "LamEsensTome":
				if ctx.Data.Quests[quest.Act3LamEsensTome].Completed() {
					return false
				}
			case "AJadeFigurine":
				if ctx.Data.Quests[quest.Act3TheGoldenBird].Completed() {
					return false
				}
			case "TheGidbinn":
				if ctx.Data.Quests[quest.Act3BladeOfTheOldReligion].Completed() {
					return false
				}
			case "HellforgeHammer":
				if ctx.Data.Quests[quest.Act4HellForge].Completed() {
					return false
				}
			}
			switch i.Name {
			case "KhalimsEye", "KhalimsBrain", "KhalimsHeart", "KhalimsFlail":
				if _, found := ctx.Data.Inventory.Find("KhalimsWill",
					item.LocationInventory,
					item.LocationStash,
					item.LocationSharedStash,
					item.LocationEquipped,
					item.LocationCube,
				); found {
					return false
				}
			case "StaffofKings", "AmuletoftheViper":
				if _, found := ctx.Data.Inventory.Find("HoradricStaff",
					item.LocationInventory,
					item.LocationStash,
					item.LocationSharedStash,
					item.LocationEquipped,
					item.LocationCube,
				); found {
					return false
				}
			}
			return true
		}
	}
	if i.ID == 567 || i.ID == 539 || i.ID == 540 {
		return true
	}

	// Skip picking up gold if inventory is full of gold.
	gold, _ := ctx.Data.PlayerUnit.FindStat(stat.Gold, 0)
	if gold.Value >= ctx.Data.PlayerUnit.MaxGold() && i.Name == "Gold" {
		ctx.Logger.Debug("Skipping gold pickup, inventory full")
		return false
	}

	// In leveling runs, pick up any non-gold item if very low on gold.
	_, isLevelingChar := ctx.Char.(context.LevelingCharacter)
	// Leveling-class characters (paladin/necro/assassin/*_leveling) build as a
	// LevelingCharacter even on farming run lists, so the broad loot-mode pickup
	// must also require an actual leveling run — otherwise a farming build would
	// loot beyond its loot filter.
	isLevelingRun := slices.Contains(ctx.CharacterCfg.Game.Runs, "leveling") || slices.Contains(ctx.CharacterCfg.Game.Runs, "leveling_sequence")
	if isLevelingChar && ctx.Data.PlayerUnit.TotalPlayerGold() >= 1000 && isAmmoOrJavelin(i) {
		return false
	}
	if isLevelingChar && IsLowGold() && i.Name != "Gold" {
		return true
	}
	// Pick up stamina potions only when needed in leveling runs.
	if isLevelingChar && i.Name == "StaminaPotion" {
		if ctx.HealthManager.ShouldPickStaminaPot() {
			return true
		}
	}

	if isLevelingChar && hasVisibleSkillBonuses(i) {
		return true
	}

	if isLevelingChar && shouldAlwaysPickupForLeveling(i) {
		return true
	}

	// Leveling route: pick up gear candidates so AutoEquip can test them for an
	// upgrade. The breadth is controlled by lootMode (leveling only; farming
	// runs never reach here). In town the flow is identify -> AutoEquip ->
	// Stash -> sell, so upgrades get equipped, loot-filter matches get stashed,
	// and everything else is sold -- only the loot filter ends up in the stash.
	if isLevelingChar && isLevelingRun && isEquippableGear(i) {
		switch levelingLootMode() {
		case "all":
			return true
		case "filter":
			// No broad gear pickup; rely on the loot filter plus the baseline
			// leveling pickups handled above (rares/sets/uniques, skillers,
			// magic jewelry/charms).
		default: // "smart"
			if i.Quality >= item.QualityMagic && classCanUse(i) {
				return true
			}
		}
	}

	// If total gold is below the minimum threshold, pick up magic and better items for selling.
	minGoldPickupThreshold := ctx.CharacterCfg.Game.MinGoldPickupThreshold
	if ctx.Data.PlayerUnit.TotalPlayerGold() < minGoldPickupThreshold && i.Quality >= item.QualityMagic {
		return true
	}

	// After all heuristics, defer to strict pickit/tier evaluation.
	// This function encapsulates the final rule logic (tiers and NIP) and
	// handles quantity blacklisting without re‑implementing it here.
	return shouldMatchRulesOnly(i)
}

func IsBlacklisted(itm data.Item) bool {
	for _, blacklisted := range context.Get().CurrentGame.BlacklistedItems {
		// Blacklist is per-game. UnitID is the safest key: it targets only the problematic ground instance.
		if itm.UnitID == blacklisted.UnitID {
			return true
		}
	}
	return false
}

// freeInventorySpaceByDroppingPotions drops surplus Healing/Mana potions from
// the inventory grid to make room for a genuinely wanted non-potion item when
// the pack is full and a town trip is not possible (the "Inventory is full and
// NO Town Portals" dead end). It keeps a small reserve so the belt can still be
// refilled, respects locked cells, and never drops rejuvenations. Returns
// whether the target item now fits.
func freeInventorySpaceByDroppingPotions(target data.Item) bool {
	ctx := context.Get()
	if itemFitsInventory(target) {
		return true
	}
	if target.IsPotion() { // never sacrifice potions to make room for a potion
		return false
	}
	ctx.RefreshInventory()

	lock := ctx.CharacterCfg.Inventory.InventoryLock
	unlocked := func(p data.Position) bool {
		return p.Y >= 0 && p.Y < len(lock) && p.X >= 0 && p.X < len(lock[p.Y]) && lock[p.Y][p.X] != 0
	}

	var droppable []data.Item
	for _, it := range ctx.Data.Inventory.ByLocation(item.LocationInventory) {
		if it.IsRejuvPotion() { // rejuvs are valuable; keep them
			continue
		}
		if (it.IsHealingPotion() || it.IsManaPotion()) && unlocked(it.Position) {
			droppable = append(droppable, it)
		}
	}

	const reserve = 2 // leave a couple of potions for belt refills
	if len(droppable) <= reserve {
		return false
	}
	for i, it := range droppable {
		if itemFitsInventory(target) {
			break
		}
		if len(droppable)-i <= reserve {
			break
		}
		ctx.Logger.Info("Dropping surplus potion to free inventory space",
			"potion", string(it.Name), "for", string(target.Name))
		blacklistItem(it)
		if err := DropInventoryItem(it); err != nil {
			ctx.Logger.Debug("Failed to drop potion while freeing space", "error", err)
			continue
		}
		ctx.RefreshInventory()
	}
	return itemFitsInventory(target)
}

// dropStrayAmmo drops arrows or bolts that ended up in the inventory: the
// pickup's spiral clicks can land on a neighboring quiver's label. They are
// never wanted and only cost inventory space until the next vendor visit.
func dropStrayAmmo() {
	ctx := context.Get()
	ctx.RefreshInventory()
	for _, it := range ctx.Data.Inventory.ByLocation(item.LocationInventory) {
		if (it.Desc().Name == "Arrows" || it.Desc().Name == "Bolts") &&
			ctx.CharacterCfg.Inventory.InventoryLock[it.Position.Y][it.Position.X] != 0 {
			ctx.Logger.Debug("Dropping arrows/bolts picked up by accident", "item", string(it.Name))
			blacklistItem(it)
			_ = DropInventoryItem(it)
		}
	}
}
