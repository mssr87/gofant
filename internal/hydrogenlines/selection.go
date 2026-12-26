// SPDX-License-Identifier: GPL-3.0-or-later

// Package hydrogenlines contains the PFANT hydrogen line-selection rules
// shared by input parsing and synthesis.
package hydrogenlines

// WingRadiusAngstrom is PFANT's distance from the line center for selecting
// candidate hydrogen profiles near a wavelength interval.
const WingRadiusAngstrom = 35

// Overlaps reports whether the line's selection window intersects the span,
// including at its endpoints. All wavelengths are in angstroms.
func Overlaps(center, start, end float64) bool {
	return center+WingRadiusAngstrom >= start && center-WingRadiusAngstrom <= end
}
