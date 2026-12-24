// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT by the PFANT contributors.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L290-L348

package numerics

import (
	"fmt"
	"math"
	"sort"
)

// Bracket returns zero-based indices for interpolation at x on a nonempty
// grid of finite values in nondecreasing order. The target must be finite and
// tolerance must be finite, positive, and in the same units as the grid.
//
// It returns the first index strictly within tolerance twice if one exists.
// Otherwise it returns the indices on either side of x, or the nearest
// endpoint twice when x is beyond the grid. outside is true when x lies
// beyond an endpoint by more than tolerance.
func Bracket(grid []float64, x, tolerance float64) (lower, upper int, outside bool, err error) {
	if len(grid) == 0 {
		return 0, 0, false, fmt.Errorf("cannot bracket on an empty grid")
	}
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0, 0, false, fmt.Errorf("bracket target must be finite, got %g", x)
	}
	if !(tolerance > 0 && tolerance <= math.MaxFloat64) {
		return 0, 0, false, fmt.Errorf("bracket tolerance must be finite and positive, got %g", tolerance)
	}
	for i, value := range grid {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, 0, false, fmt.Errorf("grid value at index %d must be finite, got %g", i, value)
		}
		if i > 0 && value < grid[i-1] {
			return 0, 0, false, fmt.Errorf("grid values decrease at index %d", i)
		}
	}

	last := len(grid) - 1
	outside = grid[0]-x > tolerance || x-grid[last] > tolerance

	// Skip points at least tolerance below x. The first remaining point
	// either matches within tolerance or is the upper neighbor.
	i := sort.Search(len(grid), func(i int) bool {
		return x-grid[i] < tolerance
	})
	if i == len(grid) {
		return last, last, outside, nil
	}
	if i == 0 || math.Abs(x-grid[i]) < tolerance {
		return i, i, outside, nil
	}
	return i - 1, i, outside, nil
}
