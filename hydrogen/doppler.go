// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's resonance-disabled branch (raiehu, conv2, conf).
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L1248-L1343

package hydrogen

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/internal/numerics"
)

func convolveDoppler(dst, offsets []float64, stark *starkProfile, griem bool) error {
	var logProfile, inverseAlpha, reduced, values [starkSamples]float64
	last := len(offsets) - 1
	for j, offset := range offsets {
		logProfile[last-j] = math.Log10(stark.raw[j])
		inverseAlpha[last-j] = stark.alpha[j]
		reduced[j] = offset / stark.width
	}
	half := stark.raw[0] / 2
	j := 1
	for j <= last && half < stark.raw[j] {
		j++
	}
	if j > last {
		return fmt.Errorf("Stark half-width lies beyond the wavelength grid")
	}
	var starkWidth float64
	switch {
	case half == stark.raw[j]:
		starkWidth = stark.alpha[j]
	case j == 1:
		starkWidth = stark.alpha[1] + (stark.alpha[1]-stark.alpha[0])*
			(math.Log10(half)-logProfile[last-1])/(logProfile[last-1]-logProfile[last])
	default:
		// PFANT's ft scans from the start, allowing the original stencil
		// choice if the reversed logarithmic profile is locally uneven.
		index := 0
		at := math.Log10(half)
		for index <= last && logProfile[index] < at {
			index++
		}
		starkWidth = numerics.QuadraticSampleAt(logProfile[:], inverseAlpha[:], at, index)
	}

	const (
		hermiteOffset = float64(float32(0.7071068))
		hermiteWeight = float64(float32(0.8862269))
	)
	dopplerHalfWidth := float64(float32(0.8325)) * stark.alphaDoppler
	useHermite := starkWidth > dopplerHalfWidth
	hermiteLimit := stark.alpha[last] - float64(hermiteOffset*stark.alphaDoppler)
	wingStart := 4 * dopplerHalfWidth
	if !griem {
		wingStart = 4 * (dopplerHalfWidth / 0x1.1f59acp+0)
	}
	for i, offset := range offsets {
		useHermite = useHermite || stark.alpha[i] >= wingStart
		if useHermite {
			if stark.alpha[i] >= hermiteLimit {
				dst[i] = stark.raw[i]
				continue
			}
			displacement := hermiteOffset * stark.width
			left, right := math.Abs(offset-displacement), offset+displacement
			if max(left, right) > offsets[last] {
				return fmt.Errorf("Doppler interpolation lies beyond the wavelength grid at sample %d", i)
			}
			leftValue := numerics.QuadraticSample(offsets, stark.normalized[:], left)
			rightValue := numerics.QuadraticSample(offsets, stark.normalized[:], right)
			dst[i] = (float64(leftValue*hermiteWeight) + float64(rightValue*hermiteWeight)) / sqrtPFANTPi
		} else {
			center := offset / stark.width
			integrate := func(sign float64) float64 {
				for j, v := range reduced {
					delta := center - sign*v
					values[j] = stark.normalized[j] * math.Exp(-float64(delta*delta))
				}
				return integrateStarkGrid(offsets, values[:])
			}
			dst[i] = (integrate(1) + integrate(-1)) / (sqrtPFANTPi * stark.width)
		}
		if !finite(dst[i]) {
			return fmt.Errorf("non-finite Doppler profile at sample %d", i)
		}
	}
	return nil
}
