// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's flin1, flinh, flin_, and faitk30.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1939-L1969
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L2122-L2311

package numerics

import "fmt"

// SynthesisFluxOptions selects PFANT's integration at one wavelength.
// The zero value uses the six-point disk-integrated formula.
type SynthesisFluxOptions struct {
	UseDiskPosition    bool
	Mu                 float64
	ExtendedQuadrature bool
}

// SynthesisFlux computes PFANT's flin1 when hydrogenDepth is nil, and
// flinh otherwise. column and opacity supply one sample per atmospheric
// layer. hydrogenDepth, if present, supplies line optical depth at those
// layers. source and depth also include the surface at index 0. depth is
// caller-owned scratch for the integrated total optical depth and must not
// alias any input.
func SynthesisFlux(depth, column, opacity, source, hydrogenDepth []float64, options SynthesisFluxOptions) (float64, error) {
	n := len(column)
	if n < 4 || len(opacity) != n || len(depth) != n+1 || len(source) != n+1 ||
		(hydrogenDepth != nil && len(hydrogenDepth) != n) {
		return 0, fmt.Errorf("invalid synthesis flux dimensions")
	}
	if options.UseDiskPosition && (options.ExtendedQuadrature || !finiteFloat(options.Mu) || options.Mu < 0 || options.Mu > 1) {
		return 0, fmt.Errorf("disk-position flux requires a direction cosine in [0, 1] and the seven-point quadrature")
	}
	for i, value := range source {
		if !finiteFloat(value) {
			return 0, fmt.Errorf("non-finite synthesis source at index %d", i)
		}
	}

	depth[0] = 0
	slope := (opacity[1] - opacity[0]) / (column[1] - column[0])
	initial := column[0] * (opacity[0] - float64(slope*column[0])/2)
	if err := IntegrateSimpsonCubic(depth[1:], column, opacity, initial); err != nil {
		return 0, err
	}
	for i, value := range hydrogenDepth {
		depth[i+1] += value
	}
	for i, value := range depth {
		if !finiteFloat(value) {
			return 0, fmt.Errorf("non-finite synthesis optical depth at index %d", i)
		}
	}

	limit := float64(float32(3.89))
	switch {
	case options.UseDiskPosition:
		limit = 4
	case options.ExtendedQuadrature:
		limit = float64(float32(5.487))
	}
	if depth[n] < limit {
		return 0, fmt.Errorf("synthesis optical depth %g is below the quadrature limit %g", depth[n], limit)
	}

	sum := 0.0
	switch {
	case options.ExtendedQuadrature:
		nodes := [26]float32{0, .05, .1, .15, .3, .45, .60, .80, 1, 1.2, 1.4, 1.6, 1.8,
			2, 2.2, 2.4, 2.6, 2.8, 3, 3.2, 3.4, 3.6, 3.8, 4.2, 4.6, 5.487}
		left := [13]float32{.032517, .047456, .046138, .036113, .019493, .011037, .006425,
			.003820, .002303, .001404, .000864, .001045, .002769}
		middle := [12]float32{.111077, .154237, .143783, .108330, .059794, .034293,
			.020169, .012060, .007308, .004473, .002761, .002757}
		right := [12]float32{.023823, .030806, .027061, .019274, .010946, .006390,
			.003796, .002292, .001398, .000860, .000533, .000396}
		var samples [len(nodes)]float64
		for i, node := range nodes {
			samples[i] = SampleOpticalDepth(depth, source, float64(node))
		}
		for i := range middle {
			term := float64(float64(left[i])*samples[2*i]) + float64(float64(middle[i])*samples[2*i+1]) +
				float64(float64(right[i])*samples[2*i+2])
			sum += term
		}
		sum += float64(float64(left[12]) * samples[25])
	case options.UseDiskPosition:
		nodes := [...]float32{.0794, .31000, .5156, .8608, 1.3107, 2.4204, 4}
		weights := [...]float32{.176273, .153405, .167016, .135428, .210244, .107848, .049787}
		for i, node := range nodes {
			sum += float64(float64(weights[i]) * SampleOpticalDepth(depth, source, float64(node)*options.Mu))
		}
	default:
		nodes := [...]float32{.038, .154, .335, .793, 1.467, 3.890}
		weights := [...]float32{.1615, .1346, .2973, .1872, .1906, .0288}
		for i, node := range nodes {
			sum += float64(float64(weights[i]) * SampleOpticalDepth(depth, source, float64(node)))
		}
	}
	if !finiteFloat(sum) {
		return 0, fmt.Errorf("non-finite synthesis flux")
	}
	return sum, nil
}

// SampleOpticalDepth selects PFANT's faitk30 cubic stencil. The caller
// supplies at least five samples, including the surface at index 0. Depths
// in the chosen stencil must be distinct.
func SampleOpticalDepth(depth, source []float64, at float64) float64 {
	last := len(depth) - 1
	start := 0
	if at >= depth[2] {
		if at > depth[last-2] {
			start = last - 3
		} else {
			// PFANT scans in layer order, even if the total optical depth
			// is locally uneven after a hydrogen profile is added.
			for i := 2; i <= last-2; i++ {
				if at <= depth[i] {
					start = i - 2
					break
				}
			}
		}
	}
	return NevilleCubic(depth[start:start+4], source[start:start+4], at)
}
