// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's ameru, optic1, and fluxis.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L1685-L1938

package hydrogen

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/internal/numerics"
)

// FluxOptions selects the quadrature used for the hydro2 flux diagnostic.
// UseDiskPosition selects intensity at direction cosine Mu. The zero value
// selects disk-integrated flux with PFANT's six-point quadrature.
type FluxOptions struct {
	Mu                 float64
	UseDiskPosition    bool
	ExtendedQuadrature bool
}

// FluxProfile holds diagnostic fluxes in PFANT's CGS convention, except
// Normalized, which is the dimensionless line-to-continuum flux ratio.
type FluxProfile struct {
	Continuum             float64
	Line, Normalized      []float64
	ContinuumOpticalDepth []float64
}

// CalculateFlux computes PFANT's continuum and line flux diagnostics.
// continuumPerHydrogen contains the continuum opacity per hydrogen nucleus
// at line center, one value per atmosphere layer.
func CalculateFlux(model atmosphere.Model, line OpticalDepthProfile, continuumPerHydrogen []float64, options FluxOptions) (FluxProfile, error) {
	n, waves := len(model.Layers), len(line.WavelengthsAngstrom)
	if n < 4 || n != line.Layers || n != len(continuumPerHydrogen) || waves == 0 || len(line.Depth)/n != waves || len(line.Depth)%n != 0 {
		return FluxProfile{}, fmt.Errorf("invalid hydrogen flux dimensions")
	}
	if options.UseDiskPosition && (!finite(options.Mu) || options.Mu < 0 || options.Mu > 1) {
		return FluxProfile{}, fmt.Errorf("direction cosine must be between zero and one")
	}
	column := make([]float64, n)
	for i, layer := range model.Layers {
		column[i] = layer.HydrogenColumn
	}
	depth := make([]float64, n+1)
	slope := (continuumPerHydrogen[1] - continuumPerHydrogen[0]) / (column[1] - column[0])
	initial := column[0] * (continuumPerHydrogen[0] - float64(slope*column[0])/2)
	if err := numerics.IntegrateSimpsonCubic(depth[1:], column, continuumPerHydrogen, initial); err != nil {
		return FluxProfile{}, fmt.Errorf("integrate continuum depth: %w", err)
	}
	if !finite(depth[n]) || depth[n] < float64(float32(3.89)) {
		return FluxProfile{}, fmt.Errorf("maximum continuum optical depth %g is below PFANT's limit", depth[n])
	}

	weights, nodes := fluxQuadrature(options)
	if depth[n] < nodes[len(nodes)-1] {
		return FluxProfile{}, fmt.Errorf("model does not reach the last continuum quadrature depth")
	}
	center := line.WavelengthsAngstrom[0]
	if !finite(center) || center <= 0 {
		return FluxProfile{}, fmt.Errorf("invalid hydrogen line center")
	}
	const cte = float64(float32(3.972257e8))
	const planck = float64(float32(2.8546e4))
	cube := (center * center) * center
	source := make([]float64, n+1)
	outer, next := model.Layers[0], model.Layers[1]
	theta0 := outer.Theta - float64(outer.GasPressure*(outer.Theta-next.Theta))/(outer.GasPressure-next.GasPressure)
	setSource := func(i int, theta float64) error {
		factor := math.Exp(-planck * theta / center)
		source[i] = cte * factor / ((1 - factor) * cube)
		if !finite(source[i]) || theta <= 0 {
			return fmt.Errorf("invalid Planck source at flux depth index %d", i)
		}
		return nil
	}
	if err := setSource(0, theta0); err != nil {
		return FluxProfile{}, err
	}
	for i, layer := range model.Layers {
		if err := setSource(i+1, layer.Theta); err != nil {
			return FluxProfile{}, err
		}
	}

	integrate := func(opticalDepth []float64) float64 {
		sum := 0.0
		for k, node := range nodes {
			// faitk30 advances linearly, checking the two ends first.
			start := 0
			if node >= opticalDepth[2] {
				if node > opticalDepth[n-2] {
					start = n - 3
				} else {
					for j := 2; j <= n-2; j++ {
						if node <= opticalDepth[j] {
							start = j - 2
							break
						}
					}
				}
			}
			value := numerics.NevilleCubic(opticalDepth[start:start+4], source[start:start+4], node)
			sum += float64(weights[k] * value)
		}
		return sum
	}
	result := FluxProfile{
		Continuum: integrate(depth), ContinuumOpticalDepth: depth[1:],
		Line: make([]float64, waves), Normalized: make([]float64, waves),
	}
	if !finite(result.Continuum) || result.Continuum == 0 {
		return FluxProfile{}, fmt.Errorf("invalid continuum flux")
	}
	total := make([]float64, n+1)
	for j := range result.Line {
		for i := 0; i < n; i++ {
			total[i+1] = depth[i+1] + line.Depth[i*waves+j]
		}
		result.Line[j] = integrate(total)
		result.Normalized[j] = result.Line[j] / result.Continuum
		if !finite(result.Normalized[j]) {
			return FluxProfile{}, fmt.Errorf("invalid flux at wavelength sample %d", j)
		}
	}
	return result, nil
}

func fluxQuadrature(options FluxOptions) (weights, depths []float64) {
	convert := func(values []float32, scale float64) []float64 {
		out := make([]float64, len(values))
		for i, value := range values {
			out[i] = float64(value) * scale
		}
		return out
	}
	if options.UseDiskPosition {
		return convert([]float32{.176273, .153405, .167016, .135428, .210244, .107848, .049787}, 1),
			convert([]float32{.0794, .31000, .5156, .8608, 1.3107, 2.4204, 4.0}, options.Mu)
	}
	if options.ExtendedQuadrature {
		extendedWeights := [26]float32{
			.032517, .111077, .071279, .154237, .076944, .143783, .063174, .108330, .038767, .059794,
			.021983, .034293, .012815, .020169, .007616, .012060, .004595, .007308, .002802, .004473, .001724, .002761,
			.001578, .002757, .000396, .002768,
		}
		return convert(extendedWeights[:], 1),
			convert([]float32{
				0, .05, .1, .20, .30, .45, .60, .80, 1, 1.2, 1.4, 1.6, 1.8,
				12.0, 2.2, 2.4, 2.6, 2.8, 3, 3.2, 3.4, 3.6, 3.8, 4.2, 4.6, 5.487,
			}, 1)
	}
	return convert([]float32{.1615, .1346, .2973, .1872, .1906, .0288}, 1),
		convert([]float32{.038, .154, .335, .793, 1.467, 3.890}, 1)
}
