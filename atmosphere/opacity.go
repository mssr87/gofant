// SPDX-License-Identifier: GPL-3.0-or-later
//
// Opacity interpolation follows PFANT's interpol_two_models routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L424-L481

package atmosphere

import (
	"fmt"
	"slices"
)

// Opacity holds the continuous opacity data available in a PFANT grid.
// Absorption and Scattering are in cm²/g and stored layer-major, with
// WavelengthsAngstrom varying fastest. StandardOpacity is in cm²/g at
// StandardWavelengthAngstrom, with one value per layer. Abundances are the
// 92 atomic-element values stored by PFANT in atomic-number order.
type Opacity struct {
	StandardWavelengthAngstrom float64
	WavelengthsAngstrom        []float64
	StandardOpacity            []float64
	Absorption                 []float64
	Scattering                 []float64
	Abundances                 [92]float64
}

// InterpolateWithOpacity loads opacity tables by zero-based input grid
// index, once per distinct selected model. The returned model and opacity
// use the same aligned layers. All selected models must share their
// wavelength grid. The loader's slices must remain valid until this call
// returns. The result owns its opacity slices.
func (g Grid) InterpolateWithOpacity(target Parameters, options Options, load func(int) (Opacity, error)) (Model, Opacity, Selection, error) {
	model, selection, plan, err := g.interpolate(target, options)
	if err != nil {
		return Model{}, Opacity{}, selection, err
	}
	if load == nil {
		return Model{}, Opacity{}, selection, fmt.Errorf("opacity loader is required")
	}
	opacity, err := plan.interpolateOpacity(g.models, load)
	if err != nil {
		return Model{}, Opacity{}, selection, err
	}
	return model, opacity, selection, nil
}

func (plan interpolationPlan) interpolateOpacity(models []Model, load func(int) (Opacity, error)) (Opacity, error) {
	var result Opacity
	var values [8][]float64
	indices := plan.indices[:]
	// A single model fills every corner, so each blend would copy its left
	// input. Keep one owned copy of the aligned opacity table.
	if slices.Equal(indices[:len(indices)-1], indices[1:]) {
		indices = indices[:1]
	}
	loaded := make(map[int]int, len(values))
	for i, index := range indices {
		if previous, ok := loaded[index]; ok {
			values[i] = slices.Clone(values[previous])
			continue
		}
		source, err := load(index)
		if err != nil {
			return Opacity{}, fmt.Errorf("load opacity for grid model %d: %w", index, err)
		}
		waves := len(source.WavelengthsAngstrom)
		layers := len(models[index].Layers)
		if waves == 0 || len(source.StandardOpacity) != layers ||
			len(source.Absorption) != layers*waves || len(source.Scattering) != layers*waves {
			return Opacity{}, fmt.Errorf("grid model %d has inconsistent opacity dimensions", index)
		}
		if i == 0 {
			if !finite(source.StandardWavelengthAngstrom) || source.StandardWavelengthAngstrom <= 0 {
				return Opacity{}, fmt.Errorf("grid model %d has an invalid standard wavelength", index)
			}
			for j, wavelength := range source.WavelengthsAngstrom {
				if !finite(wavelength) || wavelength <= 0 || (j > 0 && wavelength <= source.WavelengthsAngstrom[j-1]) {
					return Opacity{}, fmt.Errorf("grid model %d has an invalid wavelength at index %d", index, j)
				}
			}
			// PFANT takes the wavelength metadata and abundances from the
			// first selected model throughout the interpolation.
			result.StandardWavelengthAngstrom = source.StandardWavelengthAngstrom
			result.WavelengthsAngstrom = slices.Clone(source.WavelengthsAngstrom)
			result.Abundances = source.Abundances
		} else if source.StandardWavelengthAngstrom != result.StandardWavelengthAngstrom ||
			!slices.Equal(source.WavelengthsAngstrom, result.WavelengthsAngstrom) {
			return Opacity{}, fmt.Errorf("grid model %d has a different opacity wavelength grid", index)
		}

		first := plan.starts[i]
		last := first + plan.count
		width := plan.count * waves
		values[i] = make([]float64, plan.count+2*width)
		copy(values[i][:plan.count], source.StandardOpacity[first:last])
		copy(values[i][plan.count:plan.count+width], source.Absorption[first*waves:last*waves])
		copy(values[i][plan.count+width:], source.Scattering[first*waves:last*waves])
		loaded[index] = i
	}
	if len(indices) > 1 {
		if err := plan.blend(values); err != nil {
			return Opacity{}, err
		}
	}
	endAbsorption := plan.count + plan.count*len(result.WavelengthsAngstrom)
	result.StandardOpacity = values[0][:plan.count:plan.count]
	result.Absorption = values[0][plan.count:endAbsorption:endAbsorption]
	result.Scattering = values[0][endAbsorption:]
	return result, nil
}
