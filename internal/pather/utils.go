package pather

import (
	"log/slog"
	"math"
	"math/rand"
	"time"

	"github.com/hectorgimenez/d2go/pkg/data"
	"github.com/hectorgimenez/d2go/pkg/data/area"
	"github.com/hectorgimenez/d2go/pkg/data/object"
	"github.com/hectorgimenez/d2go/pkg/data/skill"
	"d2rm.local/lilith/internal/game"
	"d2rm.local/lilith/internal/utils"
)

func (pf *PathFinder) RandomMovement() {
	// Virtual 1280x720 center; MovePointer scales to actual window.
	midGameX := 640
	midGameY := 360
	x := midGameX + rand.Intn(midGameX) - (midGameX / 2)
	y := midGameY + rand.Intn(midGameY) - (midGameY / 2)
	// Use left-click movement (D2R default move button).
	pf.hid.Click(game.LeftButton, x, y)
	utils.Sleep(50)
}

func (pf *PathFinder) DistanceFromMe(p data.Position) int {
	return DistanceFromPoint(pf.data.PlayerUnit.Position, p)
}

func (pf *PathFinder) OptimizeRoomsTraverseOrder() []data.Room {
	distanceMatrix := make(map[data.Room]map[data.Room]int)

	for _, room1 := range pf.data.Rooms {
		distanceMatrix[room1] = make(map[data.Room]int)
		for _, room2 := range pf.data.Rooms {
			if room1 != room2 {
				distance := DistanceFromPoint(room1.GetCenter(), room2.GetCenter())
				distanceMatrix[room1][room2] = distance
			} else {
				distanceMatrix[room1][room2] = 0
			}
		}
	}

	currentRoom := data.Room{}
	for _, r := range pf.data.Rooms {
		if r.IsInside(pf.data.PlayerUnit.Position) {
			currentRoom = r
		}
	}

	visited := make(map[data.Room]bool)
	order := []data.Room{currentRoom}
	visited[currentRoom] = true

	for len(order) < len(pf.data.Rooms) {
		nextRoom := data.Room{}
		minDistance := math.MaxInt

		// Find the nearest unvisited room
		for _, room := range pf.data.Rooms {
			if !visited[room] && distanceMatrix[currentRoom][room] < minDistance {
				nextRoom = room
				minDistance = distanceMatrix[currentRoom][room]
			}
		}

		// Add the next room to the order of visit
		order = append(order, nextRoom)
		visited[nextRoom] = true
		currentRoom = nextRoom
	}

	return order
}

func (pf *PathFinder) MoveThroughPath(p Path, walkDuration time.Duration) {
	if pf.data.CanTeleport() {
		pf.moveThroughPathTeleport(p)
	} else {
		pf.moveThroughPathWalk(p, walkDuration)
	}
}

func (pf *PathFinder) moveThroughPathWalk(p Path, walkDuration time.Duration) {
	// NOTE: Packet-based walking (0x03) crashes D2R under Wine. Use mouse input only.
	pf.moveThroughPathWalkMouse(p, walkDuration)
}

func (pf *PathFinder) moveThroughPathWalkMouse(p Path, walkDuration time.Duration) {
	// Calculate the max distance we can walk in the given duration
	maxDistance := int(float64(25) * walkDuration.Seconds())

	inTown := pf.data.PlayerUnit.Area.IsTown()
	var dest data.Position
	if len(p) > 0 {
		last := p[len(p)-1]
		dest = data.Position{X: last.X + pf.data.AreaOrigin.X, Y: last.Y + pf.data.AreaOrigin.Y}
	}

	// Let's try to calculate how close to the window border we can go
	screenCords := data.Position{}
	for distance, pos := range p {
		screenX, screenY := pf.gameCoordsToScreenCords(p.From().X, p.From().Y, pos.X, pos.Y)

		// We reached max distance, let's stop (if we are not teleporting)
		if !pf.data.CanTeleport() && maxDistance > 0 && distance > maxDistance {
			break
		}

		// Prevent mouse overlap the HUD (virtual 720px height)
		if screenY > 605 {
			break
		}

		// We are getting out of the window, let's stop (virtual 1280x720)
		if screenX < 0 || screenY < 0 || screenX > 1280 || screenY > 720 {
			break
		}
		// Never aim a movement click at a town portal (it takes the portal),
		// or in town at an NPC (opens a dialog), unless that is where we are
		// walking to.
		if pf.nearClickHazard(data.Position{X: pos.X + pf.data.AreaOrigin.X, Y: pos.Y + pf.data.AreaOrigin.Y}, dest, inTown) {
			continue
		}
		screenCords = data.Position{X: screenX, Y: screenY}
	}

	if screenCords.X == 0 && screenCords.Y == 0 {
		return // no safe point to click this tick; the caller retries
	}
	pf.MoveCharacter(screenCords.X, screenCords.Y)
}

// nearClickHazard reports whether a world position is close to something a
// movement click would interact with in town: a town portal or an NPC.
func (pf *PathFinder) nearClickHazard(p, dest data.Position, inTown bool) bool {
	const radius = 4
	within := func(a, b data.Position, r int) bool {
		dx, dy := a.X-b.X, a.Y-b.Y
		return dx*dx+dy*dy <= r*r
	}
	for _, o := range pf.data.Objects {
		// Only a walk to the portal itself may click near it; a walk to an
		// item lying next to a portal must not step onto the portal.
		if o.IsPortal() && within(o.Position, p, radius) && !within(o.Position, dest, 2) {
			return true
		}
	}
	if !inTown {
		return false
	}
	for _, m := range pf.data.Monsters {
		if m.IsMerc() || m.IsPet() {
			continue
		}
		if within(m.Position, p, radius) && !within(m.Position, dest, radius+1) {
			return true
		}
	}
	return false
}

func hasForceMove(kb data.KeyBinding) bool {
	return (kb.Key1[0] != 0 && kb.Key1[0] != 255) || (kb.Key2[0] != 0 && kb.Key2[0] != 255)
}

func (pf *PathFinder) moveThroughPathTeleport(p Path) {
	hudBoundary := 605
	fromX, fromY := p.From().X, p.From().Y

	for i := len(p) - 1; i >= 0; i-- {
		pos := p[i]
		screenX, screenY := pf.gameCoordsToScreenCords(fromX, fromY, pos.X, pos.Y)

		if screenY > hudBoundary {
			continue
		}

		if screenX >= 0 && screenY >= 0 && screenX <= 1280 && screenY <= 720 {
			worldPos := data.Position{
				X: pos.X + pf.data.AreaOrigin.X,
				Y: pos.Y + pf.data.AreaOrigin.Y,
			}

			usePacket := pf.cfg.PacketCasting.UseForTeleport && pf.packetSender != nil

			if usePacket {
				if pf.isMouseClickTeleportZone() {
					slog.Debug("Mouse click teleport zone detected, using mouse click instead of packet",
						slog.String("area", pf.data.PlayerUnit.Area.Area().Name),
					)
					usePacket = false
				} else {
					nearBoundary := pf.isNearAreaBoundary(worldPos, 60)
					if nearBoundary {
						slog.Debug("Near area boundary detected, using mouse click instead of packet",
							slog.Int("x", worldPos.X),
							slog.Int("y", worldPos.Y),
						)
						usePacket = false
					}
				}
			}

			if usePacket {
				pf.MoveCharacter(screenX, screenY, worldPos)
			} else {
				pf.MoveCharacter(screenX, screenY)
			}
			return
		}
	}
}

func (pf *PathFinder) GetLastPathIndexOnScreen(p Path) int {
	hudBoundary := 605
	fromX, fromY := p.From().X, p.From().Y

	for i := len(p) - 1; i >= 0; i-- {
		pos := p[i]
		screenX, screenY := pf.gameCoordsToScreenCords(fromX, fromY, pos.X, pos.Y)

		// Prevent mouse overlap the HUD
		if screenY > hudBoundary {
			continue
		}

		// Check if coordinates are within screen bounds
		if screenX >= 0 && screenY >= 0 && screenX <= pf.gr.GameAreaSizeX && screenY <= pf.gr.GameAreaSizeY {
			return i
		}
	}

	return 0
}

func (pf *PathFinder) isNearAreaBoundary(pos data.Position, threshold int) bool {
	if pf.data.AreaData.Grid == nil {
		return false
	}

	distToLeft := pos.X - pf.data.AreaData.OffsetX
	distToRight := (pf.data.AreaData.OffsetX + pf.data.AreaData.Width) - pos.X
	distToTop := pos.Y - pf.data.AreaData.OffsetY
	distToBottom := (pf.data.AreaData.OffsetY + pf.data.AreaData.Height) - pos.Y

	minDistance := distToLeft
	if distToRight < minDistance {
		minDistance = distToRight
	}
	if distToTop < minDistance {
		minDistance = distToTop
	}
	if distToBottom < minDistance {
		minDistance = distToBottom
	}

	return minDistance <= threshold
}

func (pf *PathFinder) isMouseClickTeleportZone() bool {
	currentArea := pf.data.PlayerUnit.Area
	switch currentArea {
	case area.FlayerJungle, area.LowerKurast, area.RiverOfFlame:
		return true
	}
	return false
}

func (pf *PathFinder) MoveCharacter(x, y int, gamePos ...data.Position) {
	if pf.data.CanTeleport() {
		if pf.cfg.PacketCasting.UseForTeleport && pf.packetSender != nil && len(gamePos) > 0 {
			// Ensure Teleport skill is selected on right-click if using packet skill selection
			if pf.cfg.PacketCasting.UseForSkillSelection && pf.packetSender != nil {
				if pf.data.PlayerUnit.RightSkill != skill.Teleport {
					if err := pf.packetSender.SelectRightSkill(skill.Teleport); err == nil {
						utils.Sleep(50)
					}
				}
			}

			err := pf.packetSender.Teleport(gamePos[0])
			if err != nil {
				pf.hid.Click(game.RightButton, x, y)
			} else {
				utils.Sleep(int(pf.data.PlayerCastDuration().Milliseconds()))
			}
		} else {
			pf.hid.Click(game.RightButton, x, y)
		}
	} else {
		// In town, prefer the Force Move key: the character walks toward the
		// cursor without interacting with whatever is under it (the portal
		// it just came through, an NPC, the stash).
		if pf.data.PlayerUnit.Area.IsTown() && hasForceMove(pf.data.KeyBindings.ForceMove) {
			pf.hid.MovePointer(x, y)
			utils.Sleep(30)
			pf.hid.PressKeyBinding(pf.data.KeyBindings.ForceMove)
			utils.Sleep(50)
			return
		}
		// Left-click is the default D2R movement button. (Right-click is the
		// right-skill button and only produces "I can't do that here" sounds.)
		pf.hid.Click(game.LeftButton, x, y)
		utils.Sleep(50)
	}
}

func (pf *PathFinder) GameCoordsToScreenCords(destinationX, destinationY int) (int, int) {
	return pf.gameCoordsToScreenCords(pf.data.PlayerUnit.Position.X, pf.data.PlayerUnit.Position.Y, destinationX, destinationY)
}

func (pf *PathFinder) gameCoordsToScreenCords(playerX, playerY, destinationX, destinationY int) (int, int) {
	// Calculate diff between current player position and destination
	diffX := destinationX - playerX
	diffY := destinationY - playerY

	// Transform cartesian movement (World) to isometric (screen)
	// Center of virtual 1280x720 screen; Click/MovePointer scale to window.
	screenX := int((float32(diffX-diffY) * 19.8) + 640.0)
	screenY := int((float32(diffX+diffY) * 9.9) + 360.0)

	return screenX, screenY
}

func IsNarrowMap(a area.ID) bool {
	switch a {
	case area.MaggotLairLevel1, area.MaggotLairLevel2, area.MaggotLairLevel3, area.ArcaneSanctuary, area.ClawViperTempleLevel2, area.RiverOfFlame, area.ChaosSanctuary:
		return true
	}

	return false
}

func DistanceFromPoint(from data.Position, to data.Position) int {
	first := math.Pow(float64(to.X-from.X), 2)
	second := math.Pow(float64(to.Y-from.Y), 2)

	return int(math.Sqrt(first + second))
}

func (pf *PathFinder) LineOfSight(origin data.Position, destination data.Position) bool {
	dx := int(math.Abs(float64(destination.X - origin.X)))
	dy := int(math.Abs(float64(destination.Y - origin.Y)))
	sx, sy := 1, 1

	if origin.X > destination.X {
		sx = -1
	}
	if origin.Y > destination.Y {
		sy = -1
	}

	err := dx - dy

	x, y := origin.X, origin.Y

	for {
		if !pf.data.AreaData.Grid.IsWalkable(data.Position{X: x, Y: y}) {
			return false
		}
		if x == destination.X && y == destination.Y {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x += sx
		}
		if e2 < dx {
			err += dx
			y += sy
		}
	}

	return true
}

func (pf *PathFinder) HasDoorBetween(origin data.Position, destination data.Position) (bool, *data.Object) {
	path, _, pathFound := pf.GetPathFrom(origin, destination)
	if !pathFound {
		if door, found := pf.GetClosestDoor(origin); found {
			return true, door
		}
		return false, nil
	}

	for _, o := range pf.data.Objects {
		if o.IsDoor() && o.Selectable && path.Intersects(*pf.data, o.Position, 4) {
			return true, &o
		}
	}

	return false, nil
}

// BeyondPosition calculates a new position that is a specified distance beyond the target position when viewed from the start position
func (pf *PathFinder) BeyondPosition(start, target data.Position, distance int) data.Position {
	// Calculate direction vector
	dx := float64(target.X - start.X)
	dy := float64(target.Y - start.Y)

	// Normalize
	length := math.Sqrt(dx*dx + dy*dy)
	if length == 0 {
		// If positions are identical, pick arbitrary direction
		dx = 1
		dy = 0
	} else {
		dx = dx / length
		dy = dy / length
	}

	// Return position extended beyond target
	return data.Position{
		X: target.X + int(dx*float64(distance)),
		Y: target.Y + int(dy*float64(distance)),
	}
}

// breakableObjects are containers that block movement until broken.
var breakableObjects = []object.Name{
	object.Barrel, object.BarrelExploding, object.ExpansionSiegeBarrel, object.ExpansionWildernessBarrel,
	object.Urn2, object.Urn3, object.Casket, object.Casket3, object.Casket5, object.Casket6,
	object.LargeUrn1, object.LargeUrn4, object.LargeUrn5, object.Crate, object.HollowLog, object.Sarcophagus,
	object.Basket1, object.Basket2, object.ExpansionJar1, object.ExpansionJar2, object.ExpansionJar3,
	object.IceCaveJar1, object.IceCaveJar2, object.IceCaveJar3, object.IceCaveJar4, object.IceCaveJar5,
}

// GetClosestDestructible finds a breakable container right next to the player.
func (pf *PathFinder) GetClosestDestructible(position data.Position) (*data.Object, bool) {
	return pf.GetClosestDestructibleWithin(position, 2.0)
}

// GetClosestDestructibleWithin finds the closest breakable container within
// radius (used with a wider radius once the player is walking back and forth).
func (pf *PathFinder) GetClosestDestructibleWithin(position data.Position, radius float64) (*data.Object, bool) {
	var closestObject *data.Object
	minDistance := radius

	// check for breakable objects
	for _, o := range pf.data.Objects {
		for _, breakableName := range breakableObjects {
			if o.Name == breakableName && o.Selectable {
				distanceToObj := utils.CalculateDistance(position, o.Position)
				if distanceToObj < minDistance {
					minDistance = distanceToObj
					closestObject = &o
				}
			}
		}
	}

	if closestObject != nil {
		return closestObject, true
	}

	return nil, false
}

func (pf *PathFinder) GetClosestDoor(position data.Position) (*data.Object, bool) {
	const immediateVicinity = 5.0
	var closestObject *data.Object
	minDistance := immediateVicinity

	// Then, check for doors. If a closer door is found, prioritize it.
	for _, o := range pf.data.Objects {
		if o.IsDoor() && o.Selectable {
			distanceToDoor := utils.CalculateDistance(position, o.Position)
			if distanceToDoor < immediateVicinity && distanceToDoor < minDistance {
				minDistance = distanceToDoor
				closestObject = &o
			}
		}
	}

	if closestObject != nil {
		return closestObject, true
	}

	return nil, false
}

func (pf *PathFinder) GetClosestChest(position data.Position, losCheck bool) (*data.Object, bool) {
	var closestObject *data.Object
	minDistance := 20.0

	// check for breakable objects
	for _, o := range pf.data.Objects {
		if o.Selectable {
			if !o.IsChest() && !o.IsSuperChest() {
				continue
			}

			distanceToObj := utils.CalculateDistance(position, o.Position)
			if distanceToObj < minDistance {
				if !losCheck || pf.LineOfSight(position, o.Position) {
					minDistance = distanceToObj
					closestObject = &o
				}
			}
		}
	}

	if closestObject != nil {
		return closestObject, true
	}

	return nil, false
}

func (pf *PathFinder) GetClosestSuperChest(position data.Position, losCheck bool) (*data.Object, bool) {
	var closestObject *data.Object
	minDistance := 20.0

	for _, o := range pf.data.Objects {
		if !o.Selectable {
			continue
		}

		// Rely on d2go classification for super chests.
		// NOTE: This intentionally includes racks/stands if d2go marks them as SuperChest.
		if !o.IsSuperChest() {
			continue
		}

		distanceToObj := utils.CalculateDistance(position, o.Position)
		if distanceToObj < minDistance {
			if !losCheck || pf.LineOfSight(position, o.Position) {
				minDistance = distanceToObj
				closestObject = &o
			}
		}
	}

	if closestObject != nil {
		return closestObject, true
	}

	return nil, false
}
