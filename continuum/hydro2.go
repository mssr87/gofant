// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's absoru_, gaunth, tempa, and athyhe for hydro2.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L6392-L7341

// Package continuum computes continuum opacity in a stellar atmosphere.
package continuum

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
)

// Hydro2Opacity calculates the first PFANT continuum coefficient at a line
// center for each layer, in cm² per hydrogen nucleus. Hydro2 uses this value
// for flux diagnostics. Prepared equilibrium populations may serve any line.
func Hydro2Opacity(model atmosphere.Model, populations []equilibrium.HydrogenPopulation, wavelengthAngstrom float64) ([]float64, error) {
	return continuumOpacity(model, populations, wavelengthAngstrom, true)
}

// SynthesisOpacity calculates the first coefficient from the PFANT
// synthesis mode of absoru_, in cm² per hydrogen nucleus.
func SynthesisOpacity(model atmosphere.Model, populations []equilibrium.HydrogenPopulation, wavelengthAngstrom float64) ([]float64, error) {
	return continuumOpacity(model, populations, wavelengthAngstrom, false)
}

func continuumOpacity(model atmosphere.Model, populations []equilibrium.HydrogenPopulation, wavelengthAngstrom float64, hydro2 bool) ([]float64, error) {
	if len(model.Layers) == 0 || len(model.Layers) != len(populations) || !finite(wavelengthAngstrom) || wavelengthAngstrom <= 0 {
		return nil, fmt.Errorf("invalid continuum wavelength or layer dimensions")
	}
	wl := wavelengthAngstrom
	start, _ := edgeIndex(hydrogenEdges[:], wl)
	var g [19]float64
	for i := start; i < len(g); i++ {
		g[i] = boundGaunt(i+1, wl, float64(hydrogenEdges[i]), hydro2)
	}
	rayleigh := func(w float64, a, b, c float32) float64 {
		w2 := w * w
		w4 := w2 * w2
		return (single(a) + single(b)/math.Sqrt(w4) + single(c)/w4) / w4
	}
	scatterH := single(4e-24)
	if wl > 1026 {
		scatterH = rayleigh(wl, 5.799e-13, 1.422e-6, 2.784)
	}
	scatterH2 := rayleigh(max(wl, 1200), 8.14e-13, 1.28e-6, 1.61)
	opacity := make([]float64, len(populations))
	for i, p := range populations {
		theta := model.Layers[i].Theta
		if !finite(theta) || theta <= 0 || !finite(p.HydrogenNuclei) || p.HydrogenNuclei <= 0 {
			return nil, fmt.Errorf("invalid continuum inputs at layer %d", i)
		}
		coefficients, err := speciesOpacity(theta, wl, g[start:], start, hydro2)
		if err != nil {
			return nil, fmt.Errorf("continuum at layer %d: %w", i, err)
		}

		unit, pe := p.HydrogenNuclei, p.ElectronPressure
		negativeH := coefficients[0] * (p.NeutralHydrogen * pe * single(1e-26)) / unit
		molecularH := (coefficients[1] * p.MolecularHydrogen / unit) * pe
		molecularIon := coefficients[2] * (float64(p.NeutralHydrogen*single(1e-19)) * float64(p.IonizedHydrogen*single(1e-20))) / unit
		h := coefficients[3] * p.NeutralHydrogen / unit
		heIon := coefficients[4] * p.IonizedHelium / unit
		he := coefficients[5] * p.NeutralHelium / unit
		electron := single(9.559063e-13) * pe * theta / unit
		opacity[i] = negativeH + molecularH + molecularIon + h + heIon + he + electron +
			float64(scatterH*p.NeutralHydrogen)/unit + float64(scatterH2*p.MolecularHydrogen)/unit
		if !finite(opacity[i]) || opacity[i] < 0 {
			return nil, fmt.Errorf("invalid continuum opacity at layer %d", i)
		}
	}
	return opacity, nil
}

func single(x float32) float64 { return float64(x) }

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func edgeIndex(edges []float32, wavelength float64) (int, bool) {
	for i, edge := range edges {
		difference := wavelength - single(edge)
		if math.Abs(difference) <= .5 {
			return i, true
		}
		if difference < 0 {
			return i, false
		}
	}
	return len(edges) - 1, false
}

// boundGaunt is the Menzel–Pekeris/Hagihara–Soma bound-free correction.
func boundGaunt(level int, wavelength, edge float64, hydro2 bool) float64 {
	if level > 7 {
		return 1
	}
	g := [...]float32{.7973, .8762, .9075, .9247, .9358, .9436, .9494}
	difference := edge - wavelength
	if math.Abs(difference) <= .5 {
		return single(g[level-1])
	}
	n := float64(level)
	z := wavelength * (n * n) / difference
	if hydro2 && z <= single(1e-37) {
		return 0
	}
	r := math.Sqrt(z)
	poly := func(coefficients ...float32) float64 {
		value := single(coefficients[0])
		for _, c := range coefficients[1:] {
			value = float64(value*z) + single(c)
		}
		return value
	}
	var delta float64
	switch level {
	case 1:
		delta = 8 * r / math.Sqrt(z+1)
	case 2:
		delta = (16 * r * poly(3, 4) * poly(5, 4)) / math.Pow(z+4, 2.5)
	case 3:
		delta = (24 * r * poly(13, 78, 81) * poly(29, 126, 81)) / math.Pow(z+9, 4.5)
	case 4:
		delta = 32 * r * poly(197, 3152, 13056, 12288) * poly(539, 6800, 20736, 12288) / (9 * math.Pow(z+16, 6.5))
	case 5:
		delta = 40 * r * poly(1083, 36100, 372250, 1312500, 1171875) *
			poly(3467, 95700, 786250, 2062500, 1171875) / (9 * math.Pow(z+25, 8.5))
	case 6:
		k := math.Pow(z+36, 5.25)
		delta = 48 * r * (poly(38081, 1953540, 3348086e1, 2262816e2, 5458752e2, 3023309e2) / k) *
			(poly(10471, 628260, 1290902e1, 1087085e2, 34992.0e4, 3023309e2) / 25 / k)
	case 7:
		k := math.Pow(z+49, 6.25)
		delta = 56 * r * (poly(56740.9, 5560608, 1993433e2, 3248060e3, 2428999e4, 7372604e4, 6228579e4) / k) *
			(poly(229742.5, 1968907e1, 6067219e2, 8290160e3, 5002406e4, 1144025e5, 6228579e4) / 20.25 / k)
	}
	return single(5.441398) * r * n * math.Exp(-4*r*math.Atan(n/r)) * delta /
		(math.Sqrt(z+n*n) * (1 - math.Exp(-single(6.283185)*r)))
}
