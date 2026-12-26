// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's kapmol_ and selekfh routines.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L8328-L8430

// Package molecular models diatomic line absorption in PFANT synthesis.
package molecular

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/internal/numerics"
)

// Species describes one diatomic electronic system from a PFANT catalog.
// Elements use the dissociation table symbols, including A for carbon-13.
type Species struct {
	Name                          string
	Elements                      [2]string
	OscillatorStrength            float64
	DissociationEV                float64
	MassAMU                       float64
	ComponentMassAMU              [2]float64
	ComponentPartition            [2]float64
	ElectronicTermPerCM, Symmetry float64
	Bands                         []Band
}

// Band describes a vibrational transition. Wavenumber constants are in cm⁻¹.
// CentrifugalDistortionPerCM is the catalog value after its 10⁻⁶ conversion.
type Band struct {
	FranckCondon, Scale                                               float64
	VibrationalTermPerCM, RotationalPerCM, CentrifugalDistortionPerCM float64
	Lines                                                             []Transition
}

// Transition describes a rotational line within a band.
type Transition struct {
	WavelengthAngstrom, HonlLondon, J float64
}

// WingRadius returns PFANT's wavelength-dependent molecular wing cutoff.
func (line Transition) WingRadius() float64 {
	return line.WavelengthAngstrom * (float64(float32(.15)) / 5000)
}

// Layer contains the molecular population per hydrogen nucleus and Doppler
// width used for one line in one atmospheric layer.
type Layer struct {
	Population, WidthCM float64
}

// PreparedLine is ready for wavelength-dependent opacity evaluation.
type PreparedLine struct {
	Layers   []Layer
	Strength float64
}

const c = float64(float32(2.997929e10))
const hcOverKB = (float64(float32(6.6252e-27)) * c) / float64(float32(1.38046e-16))

type speciesLayer struct {
	thermal, chemical, pressureA, pressureB, pressureH, velocitySquared float64
}

// PreparedSpecies shares atmosphere-dependent quantities across its bands.
type PreparedSpecies struct {
	species Species
	layers  []speciesLayer
}

// PrepareSpecies prepares equilibrium factors for the given atmosphere.
// Microturbulence is in km/s, either one value or one per layer.
func PrepareSpecies(model atmosphere.Model, species Species, pressures equilibrium.DissociationResult, microturbulenceKMS []float64) (PreparedSpecies, error) {
	n := len(model.Layers)
	a, haveA := pressures.NeutralPressure(species.Elements[0])
	b, haveB := pressures.NeutralPressure(species.Elements[1])
	hydrogen, haveH := pressures.NeutralPressure("H")
	if !haveA || !haveB || !haveH || len(a) != n || len(b) != n || len(hydrogen) != n ||
		n == 0 || (len(microturbulenceKMS) != 1 && len(microturbulenceKMS) != n) {
		return PreparedSpecies{}, fmt.Errorf("%s: missing equilibrium pressures or invalid velocity dimensions", species.Name)
	}
	reducedMass := species.ComponentMassAMU[0] * species.ComponentMassAMU[1] / species.MassAMU
	partition := species.ComponentPartition[0] * species.ComponentPartition[1]
	if !positive(species.MassAMU) || !positive(reducedMass) || !positive(partition) ||
		!nonnegative(species.OscillatorStrength) || !nonnegative(species.DissociationEV) ||
		!finite(species.ElectronicTermPerCM) || !nonnegative(species.Symmetry) || species.Symmetry > 2 {
		return PreparedSpecies{}, fmt.Errorf("%s: invalid molecular constants", species.Name)
	}
	result := PreparedSpecies{species: species, layers: make([]speciesLayer, n)}
	for i, layer := range model.Layers {
		velocity := microturbulenceKMS[min(i, len(microturbulenceKMS)-1)] * 1e5
		if !nonnegative(velocity) || !positive(layer.Theta) ||
			!positive(a[i]) || !positive(b[i]) || !positive(hydrogen[i]) {
			return PreparedSpecies{}, fmt.Errorf("%s: invalid molecular inputs at layer %d", species.Name, i)
		}
		theta := layer.Theta
		psi := float64(species.DissociationEV*theta) + 2.5*math.Log10(theta) -
			1.5*math.Log10(reducedMass) - math.Log10(partition) - float64(float32(13.670))
		result.layers[i] = speciesLayer{
			thermal: hcOverKB * (theta / 5040), chemical: math.Pow(10, psi),
			pressureA: a[i], pressureB: b[i], pressureH: hydrogen[i],
			velocitySquared: velocity*velocity + float64(float32(1.6634e8))*(5040/theta)/species.MassAMU,
		}
	}
	return result, nil
}

// PrepareLine computes the population, Doppler width, and oscillator
// strength for a transition in a band of the prepared species.
func (prepared PreparedSpecies) PrepareLine(band Band, line Transition) (PreparedLine, error) {
	if !positive(line.WavelengthAngstrom) || !nonnegative(line.HonlLondon) || !nonnegative(line.J) ||
		!nonnegative(band.FranckCondon) || !nonnegative(band.Scale) ||
		!finite(band.VibrationalTermPerCM) || !finite(band.RotationalPerCM) || !finite(band.CentrifugalDistortionPerCM) {
		return PreparedLine{}, fmt.Errorf("invalid molecular transition at %g Å", line.WavelengthAngstrom)
	}
	species := prepared.species
	wavelengthCM := float64(float32(1e-8)) * line.WavelengthAngstrom
	strength := float64(float32(8.8525e-13)) * (wavelengthCM * wavelengthCM) * species.OscillatorStrength *
		band.FranckCondon * line.HonlLondon * band.Scale
	result := PreparedLine{Layers: make([]Layer, len(prepared.layers)), Strength: strength}
	j := line.J
	rotational := (j + 1) * j
	lower := species.ElectronicTermPerCM + band.VibrationalTermPerCM + band.RotationalPerCM*(j+1)*j
	correction := band.CentrifugalDistortionPerCM*(rotational*rotational) + 2*band.RotationalPerCM
	for i, layer := range prepared.layers {
		csc := math.Exp(-layer.thermal*lower) * (2 - species.Symmetry) * (2*j + 1) * math.Exp(layer.thermal*correction)
		population := csc * layer.chemical * layer.pressureA * layer.pressureB / layer.pressureH
		width := wavelengthCM / c * math.Sqrt(layer.velocitySquared)
		if !nonnegative(population) || !positive(width) || !nonnegative(strength) {
			return PreparedLine{}, fmt.Errorf("invalid molecular population or width at %g Å, layer %d", line.WavelengthAngstrom, i)
		}
		result.Layers[i] = Layer{Population: population, WidthCM: width}
	}
	return result, nil
}

// AddOpacity adds this line's opacity in cm² per hydrogen nucleus to dst.
// The caller supplies one destination per layer and a wavelength offset in Å.
func (line PreparedLine) AddOpacity(dst []float64, offsetAngstrom float64) {
	offsetCM := offsetAngstrom * float64(float32(1e-8))
	for i, layer := range line.Layers {
		dst[i] += numerics.DopplerProfile(offsetCM, layer.WidthCM) * line.Strength * layer.Population
	}
}

func finite(x float64) bool      { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func positive(x float64) bool    { return finite(x) && x > 0 }
func nonnegative(x float64) bool { return finite(x) && x >= 0 }
