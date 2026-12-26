// SPDX-License-Identifier: GPL-3.0-or-later
//
// Microturbulence sampling follows PFANT's turbul_ routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L7490-L7528

package hydrogen

import (
	"fmt"
	"sort"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/internal/numerics"
)

// SampleMicroturbulence interpolates velocities in km/s at the atmosphere
// layers. Depths are log Rosseland optical depths. The linear mode requires
// an increasing grid covering the atmosphere. The quadratic mode follows
// PFANT's three-point stencil and accepts either grid direction.
func SampleMicroturbulence(model atmosphere.Model, depths, velocities []float64, quadratic bool) ([]float64, error) {
	minimum := 2
	if quadratic {
		minimum = 3
	}
	if len(depths) != len(velocities) || len(depths) < minimum {
		return nil, fmt.Errorf("microturbulence interpolation requires at least %d paired samples", minimum)
	}
	direction := 1.0
	if quadratic && depths[len(depths)-1] < depths[0] {
		direction = -1
	}
	for i, depth := range depths {
		if !finite(depth) || !finite(velocities[i]) || velocities[i] < 0 ||
			(i > 0 && direction*depth <= direction*depths[i-1]) {
			return nil, fmt.Errorf("invalid microturbulence sample %d", i)
		}
	}
	samples := make([]float64, len(model.Layers))
	for i, layer := range model.Layers {
		target := layer.LogTauRoss
		j := sort.Search(len(depths), func(j int) bool { return direction*depths[j] >= direction*target })
		if !finite(target) || j == len(depths) || (!quadratic && target < depths[0]) {
			return nil, fmt.Errorf("microturbulence grid does not cover depth %g at atmosphere layer %d", target, i)
		}
		switch {
		case quadratic:
			samples[i] = numerics.QuadraticSampleAt(depths, velocities, target, j)
		case target == depths[j]:
			samples[i] = velocities[j]
		default:
			fraction := (target - depths[j-1]) / (depths[j] - depths[j-1])
			samples[i] = velocities[j-1] + float64((velocities[j]-velocities[j-1])*fraction)
		}
		if !finite(samples[i]) || samples[i] < 0 {
			return nil, fmt.Errorf("invalid interpolated microturbulence at atmosphere layer %d", i)
		}
	}
	return samples, nil
}
