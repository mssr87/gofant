package hydrogen

import (
	"slices"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestBroadenLineCarriesDopplerWidthBetweenLayers(t *testing.T) {
	layer := atmosphere.Layer{Theta: 1, ElectronPressure: 100}
	model := atmosphere.Model{Layers: []atmosphere.Layer{layer, layer, layer}}
	transition := Transition{LowerLevel: 2, UpperLevel: 3, CenterAngstrom: 6562.817, ExcitationEV: 10.199, C1: 2442.326}
	input := BroadeningLayer{NeutralHydrogenPerCM3: 1e15, MicroturbulenceKMS: 1}
	result, err := BroadenLine(model, transition, []BroadeningLayer{input, input, input})
	if err != nil {
		t.Fatal(err)
	}
	waves := len(result.OffsetsAngstrom)
	first, second, third := result.Absorption[:waves], result.Absorption[waves:2*waves], result.Absorption[2*waves:]
	if slices.Equal(first, second) {
		t.Error("expected the first layer's upper-level regime limit to differ from the carried Doppler limit")
	}
	if !slices.Equal(second, third) {
		t.Error("identical later layers should have the same carried limit and profile")
	}
}
