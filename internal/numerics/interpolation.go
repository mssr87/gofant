// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT by the PFANT contributors.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L424-L495

// Package numerics contains shared numerical primitives for GoFANT.
package numerics

import (
	"fmt"
	"math"
)

// LinearWeight returns the weight of the sample at a when interpolating
// between a and b at x. The coordinates must be finite, and tolerance must
// be finite and positive, in the same units as the coordinates.
//
// A separation strictly below tolerance selects a. Otherwise x outside the
// interval produces an extrapolation weight. The caller selects the tolerance
// and decides whether to allow extrapolation.
func LinearWeight(a, b, x, tolerance float64) float64 {
	width := b - a
	if math.Abs(width) < tolerance {
		return 1
	}
	return (b - x) / width
}

// BlendLinear fills dst with the elementwise blend of a and b using the
// given weight for a and its complement for b. A weight of one copies a
// directly. All slices must have the same length. The destination can be
// identical to either input slice. Shifted overlap is unsupported.
func BlendLinear(dst, a, b []float64, weightA float64) error {
	if len(dst) != len(a) || len(dst) != len(b) {
		return fmt.Errorf("linear blend length mismatch (destination %d, first input %d, second input %d)", len(dst), len(a), len(b))
	}
	if weightA == 1 {
		copy(dst, a)
		return nil
	}

	weightB := 1 - weightA
	for i := range dst {
		// Round both products before adding so the compiler cannot fuse a
		// multiply with the addition.
		dst[i] = float64(a[i]*weightA) + float64(b[i]*weightB)
	}
	return nil
}
