// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's ft.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1830-L1865

package numerics

import "sort"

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
	t0, t1, t2 := at-x[i-1], at-x[i], at-x[i+1]
	u0, u1, u2 := x[i+1]-x[i-1], x[i+1]-x[i], x[i]-x[i-1]
	a, b, c := t0/u0, t1/u1, t2/u2
	d, e := t0/u1, t1/u0
	upper := float64(float64(y[i+1]*a) * b)
	middle := float64(float64(y[i]*d) * c)
	lower := float64(float64(y[i-1]*e) * c)
	return upper - middle + lower
}
