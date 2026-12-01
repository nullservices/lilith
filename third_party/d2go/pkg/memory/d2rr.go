package memory

import (
	"fmt"
	"time"

	"github.com/hectorgimenez/d2go/pkg/data"
)

// d2rr.go — the D2R Reimagined host read paths, ported from the earlier d2go
// adaptation (thirdparty/d2go) and gated behind the d2rr profile. The stock
// paths are untouched.
//
// d2rr host facts (live-verified 2026-11-28/29, ReimaginedLadder 3.1.1):
//   - the offsets are NEW-BUILD game-image offsets SHARED with retail —
//     levels a retail character with them (2026-11-29). D2R_loader.dll is a
//     RETAIL client component, not part of the d2rr arrangement.
//   - the legacy ladder host = the packed D2RLoader.exe + D2RCore.dll; the
//     16.16 core chains are verified ONLY against that D2RCore.dll
//   - image pages are lazily decrypted, so individual reads can fail
//     transiently (the chains below retry)
//   - the bucket entries ARE the classic UnitAny (pPath@+0x38, stats@+0x88,
//     pInventory@+0x90) — the stock RawPlayerUnit conversion reads them

const (
	worldUnitsPerSubTileD2rr = 8.6
	mapOffsetXD2rr           = -0.07
	mapOffsetYD2rr           = -121.4
)

// D2rrMapSeed reads the current level seed through the session-root chain:
//
//	root = [game + SessionRoot]  (static slot @ 0x2A233B0)
//	node = [root + 0x18]         (head-inserted room/level node list,
//	                              linked via +0xB0)
//	seed = [node + 0xA0] or [+0xD0]  (u32; the pair marker at +4 must be
//	                              0x29A = 666, the classic set-pair shape)
//
// Level nodes get reused across transitions, so the walk checks every node.
// Verified end-to-end 2026-11-28 (the seed regenerated the live level's room
// layout exactly via lilith-map).
func (gd *GameReader) D2rrMapSeed() (uint, error) {
	if gd.offset.Profile != ProfileD2rr {
		return 0, fmt.Errorf("d2rr map seed requires the d2rr profile (current: %s)", gd.offset.Profile)
	}
	root := uintptr(gd.Process.ReadUInt(gd.Process.GetModuleBaseAddressPtr()+gd.offset.D2rr.SessionRoot, Uint64))
	if root == 0 {
		return 0, fmt.Errorf("session root slot empty")
	}
	node := uintptr(gd.Process.ReadUInt(root+0x18, Uint64))
	seen := map[uintptr]bool{}
	for n := 0; node != 0 && !seen[node] && n < 256; n++ {
		seen[node] = true
		for _, off := range []uintptr{0xA0, 0xD0} {
			seed := uint(gd.Process.ReadUInt(node+off, Uint32))
			marker := uint(gd.Process.ReadUInt(node+off+4, Uint32))
			if seed != 0 && marker == 0x29A {
				return seed, nil
			}
		}
		node = uintptr(gd.Process.ReadUInt(node+0xB0, Uint64))
	}
	return 0, fmt.Errorf("seed pair not found on any room node")
}

// D2rrCorePosition reads the verified D2RCore position chain:
//
//	[D2RCore+0x6FD218] -> heap rec -> i32 16.16 x @ +0x0C, y @ +0x10
//
// Returns the position in classic map units (sub-tiles) using the live
// calibration (waypoint: world (981,1121) = map (114,9); scale 8.6
// world-units per sub-tile).
func (gd *GameReader) D2rrCorePosition() (data.Position, bool) {
	core := gd.Process.coreBaseAddressPtr
	if core == 0 || !gd.Process.coreChainsValid {
		return data.Position{}, false
	}
	rec := uintptr(gd.Process.ReadUInt(core+gd.offset.D2rr.CorePos, Uint64))
	if rec == 0 {
		return data.Position{}, false
	}
	ix := gd.Process.ReadUInt(rec+0x0C, Uint32)
	iy := gd.Process.ReadUInt(rec+0x10, Uint32)
	if ix == 0 && iy == 0 {
		return data.Position{}, false
	}
	return data.Position{
		X: int(float64(ix)/65536.0/worldUnitsPerSubTileD2rr + mapOffsetXD2rr),
		Y: int(float64(iy)/65536.0/worldUnitsPerSubTileD2rr + mapOffsetYD2rr),
	}, true
}

// D2rrInGame reports whether the game is in a match: the verified position
// chain resolves (legacy hosting), or resolved within the last 10 s (sticky
// window). On the current D2R_loader.dll hosting the core chains are invalid,
// so it falls back to the stock player-unit InGame (the bucket/UnitAny reads
// — the proven retail path).
func (gd *GameReader) D2rrInGame() bool {
	if gd.offset.Profile != ProfileD2rr {
		return gd.InGame()
	}
	if !gd.Process.coreChainsValid {
		return gd.InGame()
	}
	if _, ok := gd.D2rrCorePosition(); ok {
		return true
	}
	return time.Since(d2rrInGameLast) < 10*time.Second
}

// d2rrInGameLast tracks the last observed in-match frame (updated by callers
// that already refresh position data).
var d2rrInGameLast time.Time

// TouchD2rrInGame updates the sticky window from an external position refresh.
func (gd *GameReader) TouchD2rrInGame(inGame bool) {
	if inGame {
		d2rrInGameLast = time.Now()
	}
}
