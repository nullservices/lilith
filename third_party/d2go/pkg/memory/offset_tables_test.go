package memory

import "testing"

// Spot checks of the per-version tables.
func TestOffsetTables(t *testing.T) {
	o := offsetsForVersion(95032)
	cases := map[string][2]uintptr{
		"UnitTable":        {o.UnitTable, 0x1EBE5F0},
		"UI":               {o.UI, 0x1ECE2E2},
		"KeyBindings":      {o.KeyBindingsOffset, 0x19E8434},
		"TZ":               {o.TZ, 0x25C9260},
		"LastGamePassword": {o.LastGamePassword, 0x260C548},
	}
	for n, c := range cases {
		if c[0] != c[1] {
			t.Errorf("95032 %s = %#x, want %#x", n, c[0], c[1])
		}
	}
	if o := offsetsForVersion(95041); o.TZ != 0x25C8250 || o.KeyBindingsOffset != 0x19E7424 {
		t.Errorf("95041 TZ/KB = %#x/%#x", o.TZ, o.KeyBindingsOffset)
	}
	if o := offsetsForVersion(93847); o.TZ != 0x25B4A10 || o.LastGameName != 0x25FD370 || o.SelectedCharName != 0x1D56215 {
		t.Errorf("93847 = %#x %#x %#x", o.TZ, o.LastGameName, o.SelectedCharName)
	}
	if offsetsForVersion(12345) != base94995 {
		t.Error("unknown build must use the base table")
	}
}

func TestVersionParsing(t *testing.T) {
	if parseBuild("3.4.95032") != 95032 || widenBuild(29496) != 95032 || widenBuild(4242) != 4242 {
		t.Error("version parsing")
	}
}
