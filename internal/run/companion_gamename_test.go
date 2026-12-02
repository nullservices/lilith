package run

import "testing"

func TestSplitGameNumber(t *testing.T) {
	cases := []struct {
		name      string
		wantBase  string
		wantNum   int
		wantWidth int
	}{
		{"baal-7", "baal-", 7, 1},
		{"baal-08", "baal-", 8, 2},
		{"chaos123", "chaos", 123, 3},
		{"mf", "mf", -1, 0},
		{"", "", -1, 0},
		{"123", "", 123, 3},
		{"baal-10", "baal-", 10, 2},
	}
	for _, c := range cases {
		base, num, width := SplitGameNumber(c.name)
		if base != c.wantBase || num != c.wantNum || width != c.wantWidth {
			t.Errorf("SplitGameNumber(%q) = (%q,%d,%d), want (%q,%d,%d)",
				c.name, base, num, width, c.wantBase, c.wantNum, c.wantWidth)
		}
	}
}

func TestFormatGameNumberRoundTrip(t *testing.T) {
	for _, name := range []string{"baal-7", "baal-08", "chaos123", "run-9"} {
		base, num, width := SplitGameNumber(name)
		if got := FormatGameNumber(base, num, width); got != name {
			t.Errorf("round trip %q -> %q", name, got)
		}
	}
	if got := FormatGameNumber("baal-", 10, 1); got != "baal-10" {
		t.Errorf("increment past width: got %q, want baal-10", got)
	}
	if got := FormatGameNumber("chaos", 9, 2); got != "chaos09" {
		t.Errorf("zero pad: got %q, want chaos09", got)
	}
}
