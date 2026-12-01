package memory

import "testing"

// Exhaustive check of every table value.
func TestOffsetTablesExhaustive(t *testing.T) {
	o94995 := offsetsForVersion(94995)
	if o94995.UnitTable != 0x1eaf470 {
		t.Errorf("94995 UnitTable = %#x, want 0x1eaf470", o94995.UnitTable)
	}
	if o94995.UI != 0x1ebf162 {
		t.Errorf("94995 UI = %#x, want 0x1ebf162", o94995.UI)
	}
	if o94995.Hover != 0x1e030a0 {
		t.Errorf("94995 Hover = %#x, want 0x1e030a0", o94995.Hover)
	}
	if o94995.Expansion != 0x1e02508 {
		t.Errorf("94995 Expansion = %#x, want 0x1e02508", o94995.Expansion)
	}
	if o94995.RosterOffset != 0x1ec5780 {
		t.Errorf("94995 Roster = %#x, want 0x1ec5780", o94995.RosterOffset)
	}
	if o94995.PanelManagerContainerOffset != 0x1e19e60 {
		t.Errorf("94995 Panel = %#x, want 0x1e19e60", o94995.PanelManagerContainerOffset)
	}
	if o94995.WidgetStatesOffset != 0x1ee7798 {
		t.Errorf("94995 WidgetStates = %#x, want 0x1ee7798", o94995.WidgetStatesOffset)
	}
	if o94995.WaypointTableOffset != 0x1d61460 {
		t.Errorf("94995 WaypointTable = %#x, want 0x1d61460", o94995.WaypointTableOffset)
	}
	if o94995.FPS != 0x1d61434 {
		t.Errorf("94995 FPS = %#x, want 0x1d61434", o94995.FPS)
	}
	if o94995.KeyBindingsOffset != 0x19d9434 {
		t.Errorf("94995 KeyBindings = %#x, want 0x19d9434", o94995.KeyBindingsOffset)
	}
	if o94995.KeyBindingsSkillsOffset != 0x1e031b0 {
		t.Errorf("94995 KeyBindingsSkills = %#x, want 0x1e031b0", o94995.KeyBindingsSkillsOffset)
	}
	if o94995.QuestInfo != 0x1ecbdf8 {
		t.Errorf("94995 QuestInfo = %#x, want 0x1ecbdf8", o94995.QuestInfo)
	}
	if o94995.TZ != 0x25ba060 {
		t.Errorf("94995 TZ = %#x, want 0x25ba060", o94995.TZ)
	}
	if o94995.Ping != 0x1e02508 {
		t.Errorf("94995 Ping = %#x, want 0x1e02508", o94995.Ping)
	}
	if o94995.LegacyGraphics != 0x1ecbf9e {
		t.Errorf("94995 LegacyGraphics = %#x, want 0x1ecbf9e", o94995.LegacyGraphics)
	}
	if o94995.CharData != 0x1e06658 {
		t.Errorf("94995 CharData = %#x, want 0x1e06658", o94995.CharData)
	}
	if o94995.SelectedCharName != 0x1d58215 {
		t.Errorf("94995 SelectedCharName = %#x, want 0x1d58215", o94995.SelectedCharName)
	}
	if o94995.LastGameName != 0x25fd370 {
		t.Errorf("94995 LastGameName = %#x, want 0x25fd370", o94995.LastGameName)
	}
	if o94995.LastGamePassword != 0x25fd3c8 {
		t.Errorf("94995 LastGamePassword = %#x, want 0x25fd3c8", o94995.LastGamePassword)
	}
	o95032 := offsetsForVersion(95032)
	if o95032.UnitTable != 0x1ebe5f0 {
		t.Errorf("95032 UnitTable = %#x, want 0x1ebe5f0", o95032.UnitTable)
	}
	if o95032.UI != 0x1ece2e2 {
		t.Errorf("95032 UI = %#x, want 0x1ece2e2", o95032.UI)
	}
	if o95032.Hover != 0x1e12220 {
		t.Errorf("95032 Hover = %#x, want 0x1e12220", o95032.Hover)
	}
	if o95032.Expansion != 0x1e11688 {
		t.Errorf("95032 Expansion = %#x, want 0x1e11688", o95032.Expansion)
	}
	if o95032.RosterOffset != 0x1ed4900 {
		t.Errorf("95032 Roster = %#x, want 0x1ed4900", o95032.RosterOffset)
	}
	if o95032.PanelManagerContainerOffset != 0x1e28fe0 {
		t.Errorf("95032 Panel = %#x, want 0x1e28fe0", o95032.PanelManagerContainerOffset)
	}
	if o95032.WidgetStatesOffset != 0x1ef6918 {
		t.Errorf("95032 WidgetStates = %#x, want 0x1ef6918", o95032.WidgetStatesOffset)
	}
	if o95032.WaypointTableOffset != 0x1d705e0 {
		t.Errorf("95032 WaypointTable = %#x, want 0x1d705e0", o95032.WaypointTableOffset)
	}
	if o95032.FPS != 0x1d705b4 {
		t.Errorf("95032 FPS = %#x, want 0x1d705b4", o95032.FPS)
	}
	if o95032.KeyBindingsOffset != 0x19e8434 {
		t.Errorf("95032 KeyBindings = %#x, want 0x19e8434", o95032.KeyBindingsOffset)
	}
	if o95032.KeyBindingsSkillsOffset != 0x1e12330 {
		t.Errorf("95032 KeyBindingsSkills = %#x, want 0x1e12330", o95032.KeyBindingsSkillsOffset)
	}
	if o95032.QuestInfo != 0x1edaf78 {
		t.Errorf("95032 QuestInfo = %#x, want 0x1edaf78", o95032.QuestInfo)
	}
	if o95032.TZ != 0x25c9260 {
		t.Errorf("95032 TZ = %#x, want 0x25c9260", o95032.TZ)
	}
	if o95032.Ping != 0x1e11688 {
		t.Errorf("95032 Ping = %#x, want 0x1e11688", o95032.Ping)
	}
	if o95032.LegacyGraphics != 0x1edb11e {
		t.Errorf("95032 LegacyGraphics = %#x, want 0x1edb11e", o95032.LegacyGraphics)
	}
	if o95032.CharData != 0x1e157d8 {
		t.Errorf("95032 CharData = %#x, want 0x1e157d8", o95032.CharData)
	}
	if o95032.SelectedCharName != 0x1d67395 {
		t.Errorf("95032 SelectedCharName = %#x, want 0x1d67395", o95032.SelectedCharName)
	}
	if o95032.LastGameName != 0x260c4f0 {
		t.Errorf("95032 LastGameName = %#x, want 0x260c4f0", o95032.LastGameName)
	}
	if o95032.LastGamePassword != 0x260c548 {
		t.Errorf("95032 LastGamePassword = %#x, want 0x260c548", o95032.LastGamePassword)
	}
	o95041 := offsetsForVersion(95041)
	if o95041.UnitTable != 0x1ebd5f0 {
		t.Errorf("95041 UnitTable = %#x, want 0x1ebd5f0", o95041.UnitTable)
	}
	if o95041.UI != 0x1ecd2e2 {
		t.Errorf("95041 UI = %#x, want 0x1ecd2e2", o95041.UI)
	}
	if o95041.Hover != 0x1e11220 {
		t.Errorf("95041 Hover = %#x, want 0x1e11220", o95041.Hover)
	}
	if o95041.Expansion != 0x1e10688 {
		t.Errorf("95041 Expansion = %#x, want 0x1e10688", o95041.Expansion)
	}
	if o95041.RosterOffset != 0x1ed3900 {
		t.Errorf("95041 Roster = %#x, want 0x1ed3900", o95041.RosterOffset)
	}
	if o95041.PanelManagerContainerOffset != 0x1e27fe0 {
		t.Errorf("95041 Panel = %#x, want 0x1e27fe0", o95041.PanelManagerContainerOffset)
	}
	if o95041.WidgetStatesOffset != 0x1ef5918 {
		t.Errorf("95041 WidgetStates = %#x, want 0x1ef5918", o95041.WidgetStatesOffset)
	}
	if o95041.WaypointTableOffset != 0x1d6f5e0 {
		t.Errorf("95041 WaypointTable = %#x, want 0x1d6f5e0", o95041.WaypointTableOffset)
	}
	if o95041.FPS != 0x1d6f5b4 {
		t.Errorf("95041 FPS = %#x, want 0x1d6f5b4", o95041.FPS)
	}
	if o95041.KeyBindingsOffset != 0x19e7424 {
		t.Errorf("95041 KeyBindings = %#x, want 0x19e7424", o95041.KeyBindingsOffset)
	}
	if o95041.KeyBindingsSkillsOffset != 0x1e11330 {
		t.Errorf("95041 KeyBindingsSkills = %#x, want 0x1e11330", o95041.KeyBindingsSkillsOffset)
	}
	if o95041.QuestInfo != 0x1ed9f78 {
		t.Errorf("95041 QuestInfo = %#x, want 0x1ed9f78", o95041.QuestInfo)
	}
	if o95041.TZ != 0x25c8250 {
		t.Errorf("95041 TZ = %#x, want 0x25c8250", o95041.TZ)
	}
	if o95041.Ping != 0x1e10688 {
		t.Errorf("95041 Ping = %#x, want 0x1e10688", o95041.Ping)
	}
	if o95041.LegacyGraphics != 0x1eda11e {
		t.Errorf("95041 LegacyGraphics = %#x, want 0x1eda11e", o95041.LegacyGraphics)
	}
	if o95041.CharData != 0x1e147d8 {
		t.Errorf("95041 CharData = %#x, want 0x1e147d8", o95041.CharData)
	}
	if o95041.SelectedCharName != 0x1d66395 {
		t.Errorf("95041 SelectedCharName = %#x, want 0x1d66395", o95041.SelectedCharName)
	}
	if o95041.LastGameName != 0x260b4f0 {
		t.Errorf("95041 LastGameName = %#x, want 0x260b4f0", o95041.LastGameName)
	}
	if o95041.LastGamePassword != 0x260b548 {
		t.Errorf("95041 LastGamePassword = %#x, want 0x260b548", o95041.LastGamePassword)
	}
	o93847 := offsetsForVersion(93847)
	if o93847.UnitTable != 0x1ead470 {
		t.Errorf("93847 UnitTable = %#x, want 0x1ead470", o93847.UnitTable)
	}
	if o93847.UI != 0x1ebd162 {
		t.Errorf("93847 UI = %#x, want 0x1ebd162", o93847.UI)
	}
	if o93847.Hover != 0x1e010a0 {
		t.Errorf("93847 Hover = %#x, want 0x1e010a0", o93847.Hover)
	}
	if o93847.Expansion != 0x1e00508 {
		t.Errorf("93847 Expansion = %#x, want 0x1e00508", o93847.Expansion)
	}
	if o93847.RosterOffset != 0x1ec3780 {
		t.Errorf("93847 Roster = %#x, want 0x1ec3780", o93847.RosterOffset)
	}
	if o93847.PanelManagerContainerOffset != 0x1e17e60 {
		t.Errorf("93847 Panel = %#x, want 0x1e17e60", o93847.PanelManagerContainerOffset)
	}
	if o93847.WidgetStatesOffset != 0x1ee5798 {
		t.Errorf("93847 WidgetStates = %#x, want 0x1ee5798", o93847.WidgetStatesOffset)
	}
	if o93847.WaypointTableOffset != 0x1d5f460 {
		t.Errorf("93847 WaypointTable = %#x, want 0x1d5f460", o93847.WaypointTableOffset)
	}
	if o93847.FPS != 0x1d5f434 {
		t.Errorf("93847 FPS = %#x, want 0x1d5f434", o93847.FPS)
	}
	if o93847.KeyBindingsOffset != 0x19d7434 {
		t.Errorf("93847 KeyBindings = %#x, want 0x19d7434", o93847.KeyBindingsOffset)
	}
	if o93847.KeyBindingsSkillsOffset != 0x1e011b0 {
		t.Errorf("93847 KeyBindingsSkills = %#x, want 0x1e011b0", o93847.KeyBindingsSkillsOffset)
	}
	if o93847.QuestInfo != 0x1ec9df8 {
		t.Errorf("93847 QuestInfo = %#x, want 0x1ec9df8", o93847.QuestInfo)
	}
	if o93847.TZ != 0x25b4a10 {
		t.Errorf("93847 TZ = %#x, want 0x25b4a10", o93847.TZ)
	}
	if o93847.Ping != 0x1e00508 {
		t.Errorf("93847 Ping = %#x, want 0x1e00508", o93847.Ping)
	}
	if o93847.LegacyGraphics != 0x1ec9f9e {
		t.Errorf("93847 LegacyGraphics = %#x, want 0x1ec9f9e", o93847.LegacyGraphics)
	}
	if o93847.CharData != 0x1e04658 {
		t.Errorf("93847 CharData = %#x, want 0x1e04658", o93847.CharData)
	}
	if o93847.SelectedCharName != 0x1d56215 {
		t.Errorf("93847 SelectedCharName = %#x, want 0x1d56215", o93847.SelectedCharName)
	}
	if o93847.LastGameName != 0x25fd370 {
		t.Errorf("93847 LastGameName = %#x, want 0x25fd370", o93847.LastGameName)
	}
	if o93847.LastGamePassword != 0x25fd3c8 {
		t.Errorf("93847 LastGamePassword = %#x, want 0x25fd3c8", o93847.LastGamePassword)
	}
}
