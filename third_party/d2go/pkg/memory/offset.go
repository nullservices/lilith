package memory

type Offset struct {
	GameData                    uintptr
	UnitTable                   uintptr
	UI                          uintptr
	Hover                       uintptr
	Expansion                   uintptr
	RosterOffset                uintptr
	PanelManagerContainerOffset uintptr
	WidgetStatesOffset          uintptr
	WaypointTableOffset         uintptr
	FPS                         uintptr
	KeyBindingsOffset           uintptr
	KeyBindingsSkillsOffset     uintptr
	QuestInfo                   uintptr
	TZ                          uintptr
	Quests                      uintptr
	Ping                        uintptr
	LegacyGraphics              uintptr
	CharData                    uintptr
	SelectedCharName            uintptr
	LastGameName                uintptr
	LastGamePassword            uintptr

	// Version is the game build code the table was selected for (e.g. 95032).
	Version int
	// Profile identifies the resolved game host (ProfileStock / ProfileD2rr).
	Profile string
	// D2rr carries the d2rr-only anchors; zero on the stock profile.
	D2rr D2rrExtra
}

// calculateOffsets dispatches on the
// game build code to a fixed per-version table, defaulting to the base table
// for unknown builds. The d2rr host gets its own table.
func calculateOffsets(process *Process) Offset {
	code := resolveVersionCode(process.exePath)
	var o Offset
	if process.profile == ProfileD2rr {
		o = d2rrOffsets()
	} else {
		o = offsetsForVersion(code)
		o.Profile = ProfileStock
	}
	o.Version = code
	return o
}

// CalculateOffsets is the exported entry point for probes and tools.
func CalculateOffsets(process *Process) Offset {
	return calculateOffsets(process)
}
