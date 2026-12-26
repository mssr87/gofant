// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's selekfh molecular Gaussian profile.

package numerics

import "math"

// DopplerProfile returns the normalized Gaussian profile for a wavelength
// offset and Doppler width in the same units. Width must be positive.
func DopplerProfile(offset, width float64) float64 {
	v := math.Abs(offset / width)
	return math.Exp(-(v * v)) / (sqrtPFANTPi * width)
}
