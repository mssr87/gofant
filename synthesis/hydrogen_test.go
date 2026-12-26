// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"slices"
	"testing"

	"github.com/mssr87/gofant/hydrogen"
)

func TestResampleOverlappingHydrogenProfiles(t *testing.T) {
	const layers = 2
	first := hydrogen.OpticalDepthProfile{
		Layers: layers, WavelengthsAngstrom: []float64{4002, 4003, 4004},
		Depth: []float64{4, 2, 0, 8, 4, 0},
	}
	second := hydrogen.OpticalDepthProfile{
		Layers: layers, WavelengthsAngstrom: []float64{4004, 4005, 4006},
		Depth: []float64{6, 3, 0, 12, 6, 0},
	}
	options := SpectrumOptions{Hydrogen: &first, HydrogenProfiles: []hydrogen.OpticalDepthProfile{second}}
	depth, start, end, err := resampleHydrogenProfiles(hydrogenProfiles(options), layers, 4000, []float64{0, 1, 2, 3, 4, 5, 6})
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{0, 0, 2, 4, 4, 8, 5, 10, 6, 12, 3, 6, 0, 0}
	if !slices.Equal(depth, want) || start != 1 || end != 6 {
		t.Fatalf("combined depth %v with active range [%d,%d), want %v and [1,6)", depth, start, end, want)
	}
}
