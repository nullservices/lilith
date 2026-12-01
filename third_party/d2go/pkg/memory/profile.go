package memory

import "strings"

// Game profiles: the stock Battle.net client plus the d2rr (D2R Reimagined)
// ladder.
//
// Retail offsets come from the per-version tables (offset_tables.go).
// CORRECTION (2026-11-30): the earlier claim that the d2rr anchors were proven
// on retail was wrong — retail (3.4.95032) dispatches to the 95032
// table, which the patch never touched.
//
// Hosting arrangements:
//   - retail: D2R.exe — plus D2R_loader.dll, a RETAIL client component of the
//     11/15 build (NOT a d2rr marker)
//   - d2rr ladder (legacy): the packed D2RLoader.exe host + D2RCore.dll
//   - d2rr (injection-style): D2R.exe + the d2rl-* mod plugin family and/or
//     D2RCore.dll
//
// The offsets are FIXED constants verified live (2026-11-28/29), ported from
// the earlier d2go adaptation (thirdparty/d2go/pkg/memory/offset.go).

const (
	ProfileStock = "stock"
	ProfileD2rr  = "d2rr"

	moduleStockBase  = "d2r.exe"
	moduleD2rrBase   = "d2rloader.exe" // legacy ladder host exe
	moduleD2rrCore   = "d2rcore.dll"   // legacy injected core
	d2rlModulePrefix = "d2rl-"         // the mod plugin DLL family
)

// D2rrExtra carries the game-image anchors that the old stock builds have no
// equivalent for. They are valid on BOTH hosts (same exe internals); the
// D2RCore.dll-based slots are gated separately (coreChainsValid).
type D2rrExtra struct {
	UnitSys     uintptr // unit-system static @ game+0x2677170 (id-resolution chain)
	CorePos     uintptr // D2RCore.dll slot @ 0x6FD218 -> 16.16 player position (legacy core)
	CoreScratch uintptr // D2RCore.dll slot @ 0x6FE520 -> click scratch (legacy core)
	CoreCtx     uintptr // D2RCore.dll slot @ 0x700480 -> game context object (legacy core)
	SessionRoot uintptr // game session object slot @ game+0x2A233B0 (seed pair route)
}

// d2rrOffsets returns the table for the D2R Reimagined ladder host (the
// packed D2RLoader.exe image, which is NOT the retail layout). Only the anchors
// live-verified against that host (2026-11-27/28) are set; zero fields mean
// "unavailable" and the readers must not dereference them.
func d2rrOffsets() Offset {
	return Offset{
		UnitTable:                   0x2A23D10, // 128-head unit hash table
		RosterOffset:                0x2A4DB90,
		PanelManagerContainerOffset: 0x3440170,
		Profile:                     ProfileD2rr,
		D2rr:                        d2rrExtra,
	}
}

var d2rrExtra = D2rrExtra{
	UnitSys:     0x2677170,
	CorePos:     0x6FD218,
	CoreScratch: 0x6FE520,
	CoreCtx:     0x700480,
	SessionRoot: 0x2A233B0,
}

// matchesGameModule reports whether a lowercased module base name belongs to a
// supported game host. The d2rr lesson: "d2rloader.exe" does NOT contain
// "d2r.exe", so both names must match explicitly.
func matchesGameModule(lowerBaseName string) bool {
	return lowerBaseName == moduleStockBase || lowerBaseName == moduleD2rrBase
}

// hasD2rrModules reports whether a process module list carries the d2rr
// markers: the legacy injected core or any d2rl-* mod plugin.
func hasD2rrModules(modules []ModuleInfo) bool {
	for _, m := range modules {
		mb := strings.ToLower(m.ModuleName)
		if i := strings.LastIndexAny(mb, `\/`); i >= 0 {
			mb = mb[i+1:]
		}
		if mb == moduleD2rrCore || strings.HasPrefix(mb, d2rlModulePrefix) {
			return true
		}
	}
	return false
}

// resolveProcessProfile classifies the game host. The exe name alone is NOT
// enough: D2R.exe hosts BOTH retail and (injection-style) d2rr — the
// difference is the mod modules in the process. D2R_loader.dll is a RETAIL
// component and must NOT classify a process as d2rr.
func resolveProcessProfile(pid uint32, fullPath string) string {
	base := strings.ToLower(fullPath)
	if i := strings.LastIndexAny(base, `\/`); i >= 0 {
		base = base[i+1:]
	}
	if base == moduleD2rrBase {
		return ProfileD2rr
	}
	if base != moduleStockBase {
		return ProfileStock
	}
	modules, err := GetProcessModules(pid)
	if err != nil {
		return ProfileStock
	}
	if hasD2rrModules(modules) {
		return ProfileD2rr
	}
	return ProfileStock
}
