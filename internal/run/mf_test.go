package run

import (
	"slices"
	"testing"

	"d2rm.local/lilith/internal/config"
)

func TestExpandMetaRuns(t *testing.T) {
	// A plain run list is untouched.
	plain := []string{"mephisto", "countess"}
	if got := expandMetaRuns(plain); !slices.Equal(got, plain) {
		t.Errorf("plain list changed: %v", got)
	}

	// nightmare_mf expands to its spots, in order.
	got := expandMetaRuns([]string{string(config.NightmareMFRun)})
	if !slices.Equal(got, mfNightmareSpots) {
		t.Errorf("nightmare_mf = %v, want %v", got, mfNightmareSpots)
	}

	// hell_mf expands to its spots.
	got = expandMetaRuns([]string{string(config.HellMFRun)})
	if !slices.Equal(got, mfHellSpots) {
		t.Errorf("hell_mf = %v, want %v", got, mfHellSpots)
	}

	// Mixed: a meta-run expands in place, other entries kept around it.
	got = expandMetaRuns([]string{"travincal", string(config.NightmareMFRun), "pit"})
	want := append(append([]string{"travincal"}, mfNightmareSpots...), "pit")
	if !slices.Equal(got, want) {
		t.Errorf("mixed = %v, want %v", got, want)
	}

	// Every expanded spot is a real, known run.
	for _, spot := range append(append([]string{}, mfNightmareSpots...), mfHellSpots...) {
		if _, ok := config.AvailableRuns[config.Run(spot)]; !ok {
			t.Errorf("MF spot %q is not a known run", spot)
		}
		if BuildRun(spot) == nil {
			t.Errorf("MF spot %q has no BuildRun case", spot)
		}
	}
}
