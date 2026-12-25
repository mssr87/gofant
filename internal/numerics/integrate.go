// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's integra and naitk3 routines.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1684-L1725
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L2052-L2100

package numerics

import (
	"fmt"
	"math"
)

// IntegrateSimpsonCubic writes the cumulative integral at each x into dst,
// with initial as its value at x[0]. It uses Simpson's rule with a cubic
// interpolation midpoint from four adjacent samples, as in PFANT's integra.
// All slices must have the same length of at least four, x must strictly
// increase, and dst must not overlap either input.
func IntegrateSimpsonCubic(dst, x, y []float64, initial float64) error {
	n := len(x)
	if n < 4 || len(y) != n || len(dst) != n {
		return fmt.Errorf("Simpson integration requires equal slice lengths of at least four")
	}
	if math.IsNaN(initial) || math.IsInf(initial, 0) {
		return fmt.Errorf("non-finite initial integral")
	}
	for i := range x {
		if math.IsNaN(x[i]) || math.IsInf(x[i], 0) || (i > 0 && x[i] <= x[i-1]) {
			return fmt.Errorf("integration coordinate %d must be finite and strictly increasing", i)
		}
		if math.IsNaN(y[i]) || math.IsInf(y[i], 0) {
			return fmt.Errorf("non-finite integration sample %d", i)
		}
	}
	dst[0] = initial
	for i := 0; i < n-1; i++ {
		first := min(max(0, i-1), n-4)
		mid := (x[i] + x[i+1]) / 2
		midValue := NevilleCubic(x[first:first+4], y[first:first+4], mid)
		spacing := x[i+1] - x[i]
		sum := y[i] + y[i+1] + float64(4*midValue)
		// PFANT divides the spacing at the first and last intervals.
		if i == 0 || i == n-2 {
			dst[i+1] = dst[i] + float64((spacing/6)*sum)
		} else {
			dst[i+1] = dst[i] + float64((sum/6)*spacing)
		}
	}
	return nil
}

// NevilleCubic evaluates PFANT's four-point Neville interpolant. The
// caller supplies four samples at distinct coordinates.
func NevilleCubic(x, y []float64, at float64) float64 {
	mix := func(u, v, fu, fv float64) float64 {
		return (float64(fu*(v-at)) - float64(fv*(u-at))) / (v - u)
	}
	f01 := mix(x[0], x[1], y[0], y[1])
	f12 := mix(x[2], x[1], y[2], y[1])
	f13 := mix(x[3], x[1], y[3], y[1])
	f012 := mix(x[0], x[2], f01, f12)
	f123 := mix(x[2], x[3], f12, f13)
	return mix(x[0], x[3], f012, f123)
}
