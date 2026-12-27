// SPDX-License-Identifier: GPL-3.0-or-later

package molecular

// VibrationalConstants contains the equilibrium molecular constants of the
// lower electronic state, in cm⁻¹.
type VibrationalConstants struct {
	OmegaE, OmegaEXE, OmegaEYE float64
	BE, AlphaE, DE, BetaE      float64
}

// Band evaluates the PFANT vibrational and rotational terms at the lower
// vibrational level. The caller supplies the Franck–Condon factor and scale.
func (c VibrationalConstants) Band(lowerLevel int, franckCondon, scale float64) Band {
	v := float64(lowerLevel) + .5
	zeroPoint := c.OmegaE/2 - c.OmegaEXE/4 + c.OmegaEYE/8
	return Band{
		FranckCondon: franckCondon, Scale: scale,
		VibrationalTermPerCM:       c.OmegaE*v - c.OmegaEXE*v*v + c.OmegaEYE*v*v*v - zeroPoint,
		RotationalPerCM:            c.BE - c.AlphaE*v,
		CentrifugalDistortionPerCM: c.DE + c.BetaE*v,
	}
}
