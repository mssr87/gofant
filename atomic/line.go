// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's popul, popadelh, and selekfh.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfant.f90

// Package atomic prepares atomic transitions for spectrum synthesis.
package atomic

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/internal/numerics"
)

// Transition holds a PFANT atomic line. IonizationStage is 1 for neutral
// and 2 for singly ionized. HydrogenBroadening, RadiativeDamping and
// ElectronBroadening use the PFANT atomic catalog conventions.
type Transition struct {
	Element            string
	IonizationStage    int
	WavelengthAngstrom float64
	ExcitationEV       float64
	LogGF              float64
	HydrogenBroadening float64
	RadiativeDamping   float64
	ElectronBroadening float64
	WingRadiusAngstrom float64
}

// WingRadius returns PFANT's minimum-adjusted line cutoff in angstroms.
func (t Transition) WingRadius() float64 {
	return max(t.WingRadiusAngstrom, t.WavelengthAngstrom*(.25/5000))
}

// PartitionTable holds the log10 partition functions for three consecutive
// ionization stages, ordered by increasing theta (5040 / temperature in K).
type PartitionTable struct {
	AtomicMass   float64 // atomic mass units
	IonizationEV [2]float64
	StartTheta   float64
	StepTheta    float64
	LogPartition [3][]float64
}

// LineLayer contains the quantities needed to evaluate the line in one layer.
type LineLayer struct {
	Population float64 // excitation and stimulated-emission factor per atom of this element
	WidthCM    float64 // Doppler width
	Damping    float64 // dimensionless Lorentz damping parameter
}

// PreparedLine is an atomic transition ready to evaluate at wavelength offsets.
type PreparedLine struct {
	Layers           []LineLayer
	scale, abundance float64
}

const (
	h  = float64(float32(6.6252e-27))
	c  = float64(float32(2.997929e10))
	kb = float64(float32(1.38046e-16))
	pi = float64(float32(math.Pi))
)

var hydrogenDampingScale = 2 * pi * math.Pow(3*(pi*pi)/single(2.44), single(.4))

type elementLayer struct {
	temperature, theta, electronPressure float64
	dopplerVelocity, relativePower       float64
	hydrogenPressure, molecularPressure  float64
	ionPopulation                        [2]float64
}

// PreparedElement holds atmospheric and partition terms shared by lines of
// the same element. Build it for one atmosphere and microturbulence profile.
type PreparedElement struct {
	table  PartitionTable
	layers []elementLayer
}

// PrepareElement computes the layer terms that are independent of transition.
// Microturbulence is in km/s, with one value for the atmosphere or one per layer.
func PrepareElement(model atmosphere.Model, populations []equilibrium.HydrogenPopulation,
	table PartitionTable, microturbulenceKMS []float64,
) (PreparedElement, error) {
	n := len(model.Layers)
	if n == 0 || len(populations) != n || (len(microturbulenceKMS) != 1 && len(microturbulenceKMS) != n) {
		return PreparedElement{}, fmt.Errorf("invalid atomic atmosphere, populations or microturbulence dimensions")
	}
	if !finite(table.AtomicMass) || table.AtomicMass <= 0 ||
		!nonnegative(table.IonizationEV[0]) || !nonnegative(table.IonizationEV[1]) ||
		!finite(table.StartTheta) || !finite(table.StepTheta) || table.StepTheta <= 0 {
		return PreparedElement{}, fmt.Errorf("invalid atomic partition table")
	}
	count := len(table.LogPartition[0])
	if count < 3 || count != len(table.LogPartition[1]) || count != len(table.LogPartition[2]) {
		return PreparedElement{}, fmt.Errorf("invalid atomic partition table dimensions")
	}
	thetaGrid := make([]float64, count)
	thetaGrid[0] = table.StartTheta
	for i := 1; i < count; i++ {
		thetaGrid[i] = thetaGrid[i-1] + table.StepTheta
		if !finite(thetaGrid[i]) || thetaGrid[i] <= thetaGrid[i-1] {
			return PreparedElement{}, fmt.Errorf("invalid atomic partition table grid")
		}
	}

	element := PreparedElement{table: table, layers: make([]elementLayer, n)}
	for i, layer := range model.Layers {
		velocity := microturbulenceKMS[min(i, len(microturbulenceKMS)-1)] * 1e5
		if !nonnegative(velocity) || !finite(layer.Theta) || layer.Theta <= 0 ||
			!finite(layer.ElectronPressure) || layer.ElectronPressure <= 0 {
			return PreparedElement{}, fmt.Errorf("invalid atomic inputs at layer %d", i)
		}
		t := 5040 / layer.Theta
		ue := single(4.8298e15) * kb * t / layer.ElectronPressure * math.Pow(t, 1.5)
		vrel := math.Sqrt(single(2.1179e8) * t * (1 + 1/table.AtomicMass))
		element.layers[i] = elementLayer{
			temperature: t, theta: layer.Theta, electronPressure: layer.ElectronPressure,
			dopplerVelocity:   math.Sqrt(velocity*velocity + single(1.6634e8)*t/table.AtomicMass),
			relativePower:     math.Pow(vrel, single(.6)),
			hydrogenPressure:  populations[i].NeutralHydrogen * kb * t,
			molecularPressure: populations[i].MolecularHydrogen * kb * t,
			ionPopulation:     ionPopulations(layer.Theta, ue, thetaGrid, table),
		}
	}
	return element, nil
}

// PrepareLine computes the layer populations and broadening for one transition.
// For carbon and oxygen, use PrepareLineWithDissociation.
// Microturbulence is in km/s, with one value for the atmosphere or one per layer.
func PrepareLine(model atmosphere.Model, populations []equilibrium.HydrogenPopulation, line Transition,
	table PartitionTable, abundancePerHydrogen float64, microturbulenceKMS []float64,
) (PreparedLine, error) {
	return PrepareLineWithDissociation(model, populations, line, table, abundancePerHydrogen, microturbulenceKMS, nil)
}

// PrepareLineWithDissociation uses the equilibrium partial pressures for carbon
// and oxygen. Their abundances are already accounted for in these pressures.
func PrepareLineWithDissociation(model atmosphere.Model, populations []equilibrium.HydrogenPopulation, line Transition,
	table PartitionTable, abundancePerHydrogen float64, microturbulenceKMS []float64, dissociation []equilibrium.DissociationLayer,
) (PreparedLine, error) {
	element, err := PrepareElement(model, populations, table, microturbulenceKMS)
	if err != nil {
		return PreparedLine{}, fmt.Errorf("%s atomic preparation: %w", line.Element, err)
	}
	return element.PrepareLine(line, abundancePerHydrogen, dissociation)
}

// PrepareLine computes one transition using the element's shared layer terms.
func (element PreparedElement) PrepareLine(line Transition, abundancePerHydrogen float64,
	dissociation []equilibrium.DissociationLayer,
) (PreparedLine, error) {
	n := len(element.layers)
	if n == 0 {
		return PreparedLine{}, fmt.Errorf("atomic element has no prepared layers")
	}
	table := element.table
	useDissociation := line.Element == "C" || line.Element == "O"
	if useDissociation {
		if len(dissociation) != n {
			return PreparedLine{}, fmt.Errorf("atomic %s requires molecular-equilibrium populations", line.Element)
		}
		abundancePerHydrogen = 1
	}
	if line.Element == "" || line.IonizationStage < 1 || line.IonizationStage > 2 ||
		!finite(line.WavelengthAngstrom) || line.WavelengthAngstrom <= 0 ||
		!nonnegative(line.ExcitationEV) || !finite(line.LogGF) || !finite(line.WingRadiusAngstrom) ||
		!nonnegative(line.HydrogenBroadening) || !nonnegative(line.RadiativeDamping) ||
		!nonnegative(line.ElectronBroadening) || !nonnegative(abundancePerHydrogen) {
		return PreparedLine{}, fmt.Errorf("invalid atomic transition or abundance for %s", line.Element)
	}
	ch, correction := line.HydrogenBroadening, 0.0
	stage := line.IonizationStage - 1
	wavelength := line.WavelengthAngstrom
	if ch < single(1e-37) {
		lower := line.ExcitationEV
		upper := single(12398.54)/wavelength + lower
		energy := table.IonizationEV[stage]
		factor := 13.5 * float64(line.IonizationStage)
		lo, hi := factor/(energy-lower), factor/(energy-upper)
		correction = single(.67)*lower + 1
		ch = (single(1.61e-33)*(hi*hi) - single(1.61e-33)*(lo*lo)) * correction
		if !nonnegative(ch) {
			return PreparedLine{}, fmt.Errorf("invalid calculated hydrogen broadening for %s", line.Element)
		}
	}
	radiative := line.RadiativeDamping
	if radiative < single(1e-37) {
		radiative = single(2.21e15) / (wavelength * wavelength)
	}

	wavelengthCM := wavelength * single(1e-8)
	wavelengthSquared := wavelengthCM * wavelengthCM
	photonEnergy := h * (c * 1e8 / wavelength)
	lineScale := math.Pow(10, line.LogGF) * single(8.8525e-13) * wavelengthSquared
	if !finite(lineScale) {
		return PreparedLine{}, fmt.Errorf("invalid oscillator strength for %s", line.Element)
	}
	result := PreparedLine{Layers: make([]LineLayer, n), scale: lineScale, abundance: abundancePerHydrogen}
	chPower := 0.0
	if ch < single(1e-20) {
		chPower = hydrogenDampingScale * math.Pow(ch, single(.4))
	}
	for i, layer := range element.layers {
		t := layer.temperature
		theta := layer.theta
		excitation := math.Pow(10, -line.ExcitationEV*theta)
		population := excitation * (1 - math.Exp(-photonEnergy/(kb*t))) * layer.ionPopulation[stage]
		if useDissociation {
			pressures := dissociation[i]
			partial := pressures.Carbon
			if line.Element == "O" {
				partial = pressures.Oxygen
			}
			if !(pressures.Hydrogen > 0) || !finite(pressures.Hydrogen) || !nonnegative(partial) {
				return PreparedLine{}, fmt.Errorf("invalid dissociation pressure for %s at layer %d", line.Element, i)
			}
			population = float64(population*partial) / pressures.Hydrogen
		}
		width := wavelengthCM / c * layer.dopplerVelocity
		gh := ch + correction*t
		if ch < single(1e-20) {
			gh = chPower * layer.relativePower
		}
		gamma := radiative + (line.ElectronBroadening*layer.electronPressure+gh*(layer.hydrogenPressure+single(1.0146)*layer.molecularPressure))/(kb*t)
		damping := gamma * wavelengthSquared / (single(3.76727e11) * width)
		if !nonnegative(population) || !finite(width) || width <= 0 || !nonnegative(damping) {
			return PreparedLine{}, fmt.Errorf("invalid atomic population or width for %s at layer %d", line.Element, i)
		}
		result.Layers[i] = LineLayer{Population: population, WidthCM: width, Damping: damping}
	}
	return result, nil
}

func ionPopulations(theta, ue float64, grid []float64, table PartitionTable) [2]float64 {
	var u [3]float64
	last := len(grid) - 1
	for i, column := range table.LogPartition {
		var value float64
		if theta < grid[last-1] {
			value = numerics.QuadraticSample(grid, column, theta)
		} else {
			slope := (column[last] - column[last-1]) / table.StepTheta
			intercept := column[last-1] - slope*grid[last-1]
			value = slope*theta + intercept
		}
		u[i] = math.Exp(single(2.302585) * value)
	}
	x := u[0] / (u[1] * ue) * math.Pow(10, table.IonizationEV[0]*theta)
	y := 0.0
	if exponent := table.IonizationEV[1] * theta; exponent < 77 {
		y = u[2] * ue / u[1] * math.Pow(10, -exponent)
	}
	denominator := 1 + x + y
	return [2]float64{(1 / u[0]) * (x / denominator), (1 / u[1]) * (1 / denominator)}
}

// AddOpacity adds the line's contribution in cm² per hydrogen nucleus to
// dst at the supplied signed offset in angstroms. dst has one value per layer.
func (line PreparedLine) AddOpacity(dst []float64, offsetAngstrom float64) {
	for i, layer := range line.Layers {
		v := math.Abs(offsetAngstrom * single(1e-8) / layer.WidthCM)
		dst[i] += numerics.Voigt(layer.Damping, v, layer.WidthCM) * layer.Population * line.scale * line.abundance
	}
}

func single(x float32) float64   { return float64(x) }
func finite(x float64) bool      { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func nonnegative(x float64) bool { return finite(x) && x >= 0 }
