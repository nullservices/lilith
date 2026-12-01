package memory

// Per-version offset tables
// disassembled directly from its offsets functions:
//
//	offsets94995 @ 0x9de3e0  base table (also the default for unknown builds)
//	offsets95032 @ 0x9ddc80  base, 17 fields +0xF180, KeyBindings +0xF000, TZ +0xF200
//	offsets95041 @ 0x9ddf00  base, 17 fields +0xE180, KeyBindings +0xDFF0, TZ +0xE1F0
//	offsets93847 @ 0x9de180  base, 15 fields + KeyBindings -0x2000, TZ = 0x25B4A10
//
// The dispatcher compares 0x17341 (95041),
// 0x17338 (95032) and 0x16E97 (93847); anything else uses the base table.
// The code is the build number from the version STRING ("3.4.95032"); the
// fixed-info build field only holds its low 16 bits (29496 == 95032 & 0xFFFF).
//
// GameData and Quests are unused (zero).

var base94995 = Offset{
	UnitTable:                   0x1EAF470,
	UI:                          0x1EBF162,
	Hover:                       0x1E030A0,
	Expansion:                   0x1E02508,
	RosterOffset:                0x1EC5780,
	PanelManagerContainerOffset: 0x1E19E60,
	WidgetStatesOffset:          0x1EE7798,
	WaypointTableOffset:         0x1D61460,
	FPS:                         0x1D61434,
	KeyBindingsOffset:           0x19D9434,
	KeyBindingsSkillsOffset:     0x1E031B0,
	QuestInfo:                   0x1ECBDF8,
	TZ:                          0x25BA060,
	Ping:                        0x1E02508,
	LegacyGraphics:              0x1ECBF9E,
	CharData:                    0x1E06658,
	SelectedCharName:            0x1D58215,
	LastGameName:                0x25FD370,
	LastGamePassword:            0x25FD3C8,
}

// knownVersions are the build codes with dedicated tables.
var knownVersions = []int{93847, 94995, 95032, 95041}

// deltaFields lists, in loop order, the fields shifted by the
// per-version delta (17 fields; 93847 shifts the first 15 + KeyBindings).
func deltaFields(o *Offset) []*uintptr {
	return []*uintptr{
		&o.UnitTable, &o.UI, &o.Hover, &o.Expansion, &o.RosterOffset,
		&o.PanelManagerContainerOffset, &o.WidgetStatesOffset, &o.WaypointTableOffset,
		&o.FPS, &o.KeyBindingsSkillsOffset, &o.QuestInfo, &o.Ping, &o.LegacyGraphics,
		&o.CharData, &o.SelectedCharName, &o.LastGameName, &o.LastGamePassword,
	}
}

func shifted(n int, delta int64) Offset {
	o := base94995
	for i, f := range deltaFields(&o) {
		if i >= n {
			break
		}
		*f = uintptr(int64(*f) + delta)
	}
	return o
}

// offsetsForVersion returns the table for a build code (base table for
// unknown codes).
func offsetsForVersion(code int) Offset {
	switch code {
	case 95032:
		o := shifted(17, 0xF180)
		o.KeyBindingsOffset += 0xF000
		o.TZ += 0xF200
		return o
	case 95041:
		o := shifted(17, 0xE180)
		o.KeyBindingsOffset += 0xDFF0
		o.TZ += 0xE1F0
		return o
	case 93847:
		// 15 of the shared fields plus KeyBindings; LastGameName and
		// LastGamePassword keep their base values.
		o := shifted(15, -0x2000)
		o.KeyBindingsOffset -= 0x2000
		o.TZ = 0x25B4A10
		return o
	default:
		return base94995
	}
}

// IsKnownVersion reports whether the code has a dedicated table.
func IsKnownVersion(code int) bool {
	for _, v := range knownVersions {
		if v == code {
			return true
		}
	}
	return false
}
