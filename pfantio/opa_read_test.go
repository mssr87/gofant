// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestReadOpacityRestoresCoefficientsAndPressures(t *testing.T) {
	model := atmosphere.Model{Layers: []atmosphere.Layer{{Theta: .9, ElectronPressure: 1, GasPressure: 8}}}
	fileModel := atmosphere.Model{Layers: []atmosphere.Layer{{ElectronPressure: .75, GasPressure: 16}}}
	want := atmosphere.Opacity{
		StandardWavelengthAngstrom: 5000,
		WavelengthsAngstrom:        []float64{6500, 6600},
		StandardOpacity:            []float64{.25},
		Absorption:                 []float64{.125, .5},
		Scattering:                 []float64{.0625, .25},
		Abundances:                 [92]float64{12, 10.93},
	}
	var text bytes.Buffer
	if err := WriteOpacity(&text, fileModel, want); err != nil {
		t.Fatal(err)
	}
	gotModel, gotOpacity, err := ReadOpacity(&text, model)
	if err != nil {
		t.Fatal(err)
	}
	if got := gotModel.Layers[0]; got != (atmosphere.Layer{Theta: .9, ElectronPressure: .75, GasPressure: 16}) {
		t.Errorf("read layer %+v", got)
	}
	if got := model.Layers[0]; got != (atmosphere.Layer{Theta: .9, ElectronPressure: 1, GasPressure: 8}) {
		t.Errorf("input layer changed to %+v", got)
	}
	if !reflect.DeepEqual(gotOpacity, want) {
		t.Errorf("read opacity %+v, want %+v", gotOpacity, want)
	}
}
