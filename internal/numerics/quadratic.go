// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's ft and ft2.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1830-L1865
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1978-L2045

package numerics

import (
	"fmt"
	"sort"
)

// QuadraticSample implements ft's three-sample interpolation on an increasing
// grid, including extrapolation from either end triplet. The inputs must
// have matching lengths and at least three samples.
func QuadraticSample(x, y []float64, at float64) float64 {
	return QuadraticSampleAt(x, y, at, sort.SearchFloat64s(x, at))
}

// QuadraticSampleAt uses the supplied lower-bound search index.
func QuadraticSampleAt(x, y []float64, at float64, i int) float64 {
	if i < len(x) && at == x[i] {
		return y[i]
	}
	i = min(max(i, 1), len(x)-2)
	return quadraticStencil(at, x[i-1], x[i], x[i+1], y[i-1], y[i], y[i+1])
}

func quadraticStencil(at, x0, x1, x2, y0, y1, y2 float64) float64 {
	t0, t1, t2 := at-x0, at-x1, at-x2
	u0, u1, u2 := x2-x0, x2-x1, x1-x0
	a, b, c := t0/u0, t1/u1, t2/u2
	d, e := t0/u1, t1/u0
	upper := float64(float64(y2*a) * b)
	middle := float64(float64(y1*d) * c)
	lower := float64(float64(y0*e) * c)
	return upper - middle + lower
}

// ResampleQuadratic applies PFANT ft2's stencil to the increasing grids used
// by nulbad. The source needs at least three samples, and targets must be
// nondecreasing and within the source range. The destination must have the
// same length as targets and may be identical to targets. It must not
// overlap x or y.
func ResampleQuadratic(dst, x, y, targets []float64) error {
	if len(x) < 3 || len(x) != len(y) || len(dst) != len(targets) {
		return fmt.Errorf("quadratic resampling requires at least three paired source samples and a matching destination")
	}
	for i, coordinate := range x {
		if !finiteFloat(coordinate) || !finiteFloat(y[i]) || (i > 0 && coordinate <= x[i-1]) {
			return fmt.Errorf("invalid quadratic source sample at index %d", i)
		}
	}
	for i, target := range targets {
		if !finiteFloat(target) || (i > 0 && target < targets[i-1]) {
			return fmt.Errorf("quadratic targets must be finite and nondecreasing at index %d", i)
		}
		if target < x[0] || target > x[len(x)-1] {
			return fmt.Errorf("quadratic target %g at index %d is outside [%g, %g]", target, i, x[0], x[len(x)-1])
		}
	}

	j := 0
	for i, target := range targets {
		for x[j] < target {
			j++
		}
		dst[i] = QuadraticSampleAt(x, y, target, j)
	}
	return nil
}

// ResampleUniformQuadratic applies the ft2 stencil to increasing uniform
// grids with the same start. The caller supplies finite start and positive
// spacings and a destination grid within the input. dst must not alias y.
// Coordinates use the same rounded start+i*step expression as PFANT.
func ResampleUniformQuadratic(dst, y []float64, start, sourceStep, targetStep float64) error {
	if len(y) < 3 {
		return fmt.Errorf("quadratic resampling requires at least three source samples")
	}
	sourceAt := func(i int) float64 { return start + float64(float64(i)*sourceStep) }
	previous := sourceAt(0)
	for i, value := range y {
		x := sourceAt(i)
		if !finiteFloat(value) || !finiteFloat(x) || (i > 0 && x <= previous) {
			return fmt.Errorf("invalid quadratic source sample at index %d", i)
		}
		previous = x
	}
	j := 0
	xj := start
	for i := range dst {
		target := start + float64(float64(i)*targetStep)
		for xj < target {
			j++
			xj = sourceAt(j)
		}
		if xj == target {
			dst[i] = y[j]
			continue
		}
		middle := min(max(j, 1), len(y)-2)
		dst[i] = quadraticStencil(target, sourceAt(middle-1), sourceAt(middle), sourceAt(middle+1),
			y[middle-1], y[middle], y[middle+1])
	}
	return nil
}
