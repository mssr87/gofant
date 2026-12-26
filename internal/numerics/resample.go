// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's ftlin3 and ftlin3h.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1880-L1934
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfant.f90#L1101-L1156

package numerics

import (
	"fmt"
	"math"
)

// ResampleLinear interpolates y from an increasing grid x onto nondecreasing
// targets. It preserves exact samples and reports requests outside the grid.
// The destination must have the same length as targets and must not alias x
// or y. It may be identical to targets. Shifted overlap is unsupported.
func ResampleLinear(dst, x, y, targets []float64) error {
	return resampleLinear(dst, x, y, targets, false)
}

// ResampleHydrogenDepth applies ftlin3h to a full, increasing wavelength
// grid. Samples outside the profile become zero. The returned bounds use
// the same zero-based comparisons as PFANT's synthesis: start <= i < end.
// The bounds are search sentinels and can describe an empty interval or
// extend beyond the destination. The slice lengths and ordering must satisfy
// the same requirements as ResampleLinear.
func ResampleHydrogenDepth(dst, x, depth, targets []float64) (start, end int, err error) {
	if err := resampleLinear(dst, x, depth, targets, true); err != nil {
		return 0, 0, err
	}
	if len(dst) == 0 {
		return 0, 0, nil
	}

	const cutoff = float64(float32(1e-38))
	for start < len(dst) && dst[start] <= cutoff {
		start++
	}
	if start == len(dst)-1 {
		start = 0
	}
	end = start + 1
	for end < len(dst) && dst[end] > cutoff {
		end++
	}
	if dst[len(dst)-1] != 0 {
		end = len(dst) - 1
	}
	return start, end, nil
}

func resampleLinear(dst, x, y, targets []float64, zeroOutside bool) error {
	if len(x) == 0 || len(x) != len(y) || len(dst) != len(targets) {
		return fmt.Errorf("invalid linear interpolation dimensions")
	}
	for i, coordinate := range x {
		if !finiteFloat(coordinate) || !finiteFloat(y[i]) || (i > 0 && coordinate <= x[i-1]) {
			return fmt.Errorf("invalid interpolation source sample at index %d", i)
		}
	}
	for i, target := range targets {
		if !finiteFloat(target) || (i > 0 && target < targets[i-1]) {
			return fmt.Errorf("interpolation targets must be finite and nondecreasing at index %d", i)
		}
		if !zeroOutside && (target < x[0] || target > x[len(x)-1]) {
			return fmt.Errorf("interpolation target %g at index %d is outside [%g, %g]", target, i, x[0], x[len(x)-1])
		}
	}
	j := 0
	for i, target := range targets {
		for j < len(x) && x[j] < target {
			j++
		}
		switch {
		case j < len(x) && target == x[j]:
			dst[i] = y[j]
		case j == 0 || j == len(x):
			dst[i] = 0
		default:
			weight := (target - x[j-1]) / (x[j] - x[j-1])
			dst[i] = y[j-1] + float64((y[j]-y[j-1])*weight)
		}
	}
	return nil
}

func finiteFloat(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
