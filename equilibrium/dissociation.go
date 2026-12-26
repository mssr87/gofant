// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's sat4 and die routines.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L7609-L8088

package equilibrium

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
)

// DissociationTable contains PFANT's chemical equilibrium coefficients.
// Elements are in file order, starting with hydrogen and helium.
type DissociationTable struct {
	Elements      []DissociationElement
	Molecules     []DissociationMolecule
	MaxIterations int
	Tolerance     float64
	DampUpdates   bool
}

// DissociationElement gives the first ionization energy and statistical
// weights of the neutral atom and its first ion.
type DissociationElement struct {
	Symbol                         string
	AtomicNumber                   int
	IonizationEV                   float64
	NeutralWeight, IonWeight       int
	LogAbundanceRelativeToHydrogen float64
}

// DissociationMolecule gives the coefficients of log10 K in ascending
// powers of theta and the atomic constituents.
type DissociationMolecule struct {
	Name         string
	Coefficients [5]float64
	Constituents []DissociationConstituent
}

// DissociationConstituent identifies an element and its count in a molecule.
type DissociationConstituent struct {
	AtomicNumber, Count int
}

// DissociationLayer reports pressures in dyn/cm². Hydrogen, Carbon and Oxygen
// are the atomic partial pressures used for PFANT's carbon and oxygen lines.
type DissociationLayer struct {
	Hydrogen, Carbon, Oxygen, Electron float64
}

const dissociationLogScale = float64(float32(4.342945e-1))
const dissociationFloor = float64(float32(1e-30))

// DissociationPressures solves the layer-wise PFANT chemical equilibrium.
// The abundance offset in dex corresponds to main_afstar. Iteration starts
// at the outermost layer and carries the pressures into the next layer.
func DissociationPressures(model atmosphere.Model, table DissociationTable, abundanceOffsetDex float64) ([]DissociationLayer, error) {
	result, err := SolveDissociation(model, table, abundanceOffsetDex)
	return result.Layers, err
}

// DissociationResult holds the neutral atomic pressures, in atmosphere order.
type DissociationResult struct {
	Layers  []DissociationLayer
	partial map[string][]float64
}

// NeutralPressure returns the named element's partial pressures in dyn/cm².
// The result is borrowed and must be treated as read-only.
func (result DissociationResult) NeutralPressure(symbol string) ([]float64, bool) {
	data, ok := result.partial[symbol]
	return data, ok
}

// SolveDissociation computes pressures for all elements in a PFANT table.
func SolveDissociation(model atmosphere.Model, table DissociationTable, abundanceOffsetDex float64) (DissociationResult, error) {
	const (
		hydrogen = 1
		helium   = 2
	)
	if len(model.Layers) == 0 || len(table.Elements) < 4 || table.MaxIterations < 1 ||
		!finite(table.Tolerance) || table.Tolerance <= 0 || !finite(abundanceOffsetDex) {
		return DissociationResult{}, fmt.Errorf("invalid molecular equilibrium inputs")
	}
	if table.Elements[0].AtomicNumber != hydrogen || table.Elements[0].Symbol != "H" ||
		table.Elements[1].AtomicNumber != helium || table.Elements[1].Symbol != "HE" {
		return DissociationResult{}, fmt.Errorf("dissociation elements must begin with H and HE")
	}
	state := dissociationState{
		electron:     float64(float32(1e-10)),
		logConstants: make([]float64, len(table.Molecules)),
	}
	var seen [99]bool
	var carbon, oxygen int
	for _, element := range table.Elements {
		z := element.AtomicNumber
		if z < 1 || z >= len(seen) || seen[z] || !finite(element.IonizationEV) ||
			element.IonizationEV <= 0 || element.NeutralWeight <= 0 || element.IonWeight <= 0 {
			return DissociationResult{}, fmt.Errorf("invalid dissociation element %q (atomic number %d)", element.Symbol, z)
		}
		seen[z] = true
		switch element.Symbol {
		case "C":
			carbon = z
		case "O":
			oxygen = z
		}
		logAbundance := element.LogAbundanceRelativeToHydrogen + abundanceOffsetDex
		switch z {
		case hydrogen:
			logAbundance = 0
		case helium:
			logAbundance = -1
		}
		abundance := math.Exp(logAbundance / dissociationLogScale)
		if !finite(abundance) || abundance <= 0 {
			return DissociationResult{}, fmt.Errorf("invalid dissociation abundance for %s", element.Symbol)
		}
		state.abundance[z] = abundance
		// Both operands of the first product are default-real in PFANT.
		const ionScale float32 = .661
		weightRatio := float32(float32(element.IonWeight)*ionScale) / float32(element.NeutralWeight)
		state.ionWeight[z] = float64(weightRatio)
		state.pressure[z] = float64(float32(1e-20))
	}
	if carbon == 0 || oxygen == 0 {
		return DissociationResult{}, fmt.Errorf("dissociation table must include C and O")
	}
	for _, molecule := range table.Molecules {
		if len(molecule.Constituents) == 0 {
			return DissociationResult{}, fmt.Errorf("dissociation molecule %q has no constituents", molecule.Name)
		}
		for _, coefficient := range molecule.Coefficients {
			if !finite(coefficient) {
				return DissociationResult{}, fmt.Errorf("invalid dissociation coefficient for %s", molecule.Name)
			}
		}
		for _, constituent := range molecule.Constituents {
			z := constituent.AtomicNumber
			if z < 1 || z >= len(seen) || !seen[z] || constituent.Count < 1 {
				return DissociationResult{}, fmt.Errorf("invalid constituent of dissociation molecule %s", molecule.Name)
			}
		}
	}
	out := DissociationResult{
		Layers:  make([]DissociationLayer, len(model.Layers)),
		partial: make(map[string][]float64, len(table.Elements)),
	}
	for _, element := range table.Elements {
		if _, exists := out.partial[element.Symbol]; exists || element.Symbol == "" {
			return DissociationResult{}, fmt.Errorf("invalid or duplicate dissociation symbol %q", element.Symbol)
		}
		out.partial[element.Symbol] = make([]float64, len(model.Layers))
	}
	for i, layer := range model.Layers {
		if !finite(layer.Theta) || layer.Theta <= 0 || !finite(layer.GasPressure) || layer.GasPressure <= 0 {
			return DissociationResult{}, fmt.Errorf("invalid molecular equilibrium temperature or gas pressure at layer %d", i)
		}
		if err := state.solve(5040/layer.Theta, layer.GasPressure, table); err != nil {
			return DissociationResult{}, fmt.Errorf("molecular equilibrium at layer %d: %w", i, err)
		}
		for _, element := range table.Elements {
			out.partial[element.Symbol][i] = state.pressure[element.AtomicNumber] + dissociationFloor
		}
		out.Layers[i] = DissociationLayer{
			Hydrogen: state.pressure[hydrogen] + dissociationFloor,
			Carbon:   state.pressure[carbon] + dissociationFloor,
			Oxygen:   state.pressure[oxygen] + dissociationFloor,
			Electron: state.electron,
		}
	}
	return out, nil
}

type dissociationState struct {
	pressure, abundance, ionWeight [99]float64
	electron                       float64
	logConstants                   []float64
}

func (state *dissociationState) solve(temperature, pg float64, table DissociationTable) error {
	const hydrogen, helium = 1, 2
	theta := 5040 / temperature
	heliumRatio := state.abundance[helium] / state.abundance[hydrogen]
	var ionization, available [99]float64
	temperature25 := temperature * temperature * math.Sqrt(temperature)
	for _, element := range table.Elements {
		z := element.AtomicNumber
		ionization[z] = state.ionWeight[z] * temperature25 * math.Exp(-element.IonizationEV*theta/dissociationLogScale)
	}
	for i, molecule := range table.Molecules {
		value := molecule.Coefficients[4]
		for j := 3; j >= 0; j-- {
			value = float64(value*theta) + molecule.Coefficients[j]
		}
		state.logConstants[i] = value
	}

	const (
		c1 = float64(float32(.1196952e-02))
		c2 = float64(float32(.2125713e-01))
		c3 = float64(float32(.1545253))
		c4 = float64(float32(-.5161452e+01))
		c5 = float64(float32(.1277356e+02))
	)
	h2Term := float64(c1*theta) - c2
	h2Term = float64(h2Term*theta) + c3
	h2Log := float64(h2Term*c4*theta) + c5
	h2Constant := math.Exp(h2Log / dissociationLogScale)
	ph, err := initialHydrogenPressure(theta, pg, heliumRatio, ionization[hydrogen], h2Constant)
	if err != nil {
		return err
	}
	totalHydrogen := ph + 2*(ph*ph/h2Constant) + math.Sqrt(ionization[hydrogen]*ph)
	for _, element := range table.Elements {
		z := element.AtomicNumber
		available[z] = state.abundance[z] * totalHydrogen
	}
	if ph > state.pressure[hydrogen] {
		scale := math.Exp(-5 * theta / dissociationLogScale)
		for _, element := range table.Elements {
			z := element.AtomicNumber
			state.pressure[z] = available[z] * scale
		}
		state.pressure[hydrogen] = ph
	}

	maxMoleculeLog := math.Log10(pg) + 1
	for iteration := 0; iteration <= table.MaxIterations; iteration++ {
		var residual, slope [99]float64
		for _, element := range table.Elements {
			z := element.AtomicNumber
			slope[z] = 1 + ionization[z]/state.electron
			residual[z] = float64(state.pressure[z]*slope[z]) - available[z]
		}
		for i, molecule := range table.Molecules {
			logPressure := -state.logConstants[i]
			for _, atom := range molecule.Constituents {
				logPressure += float64(float64(atom.Count) * math.Log10(state.pressure[atom.AtomicNumber]))
			}
			if logPressure > maxMoleculeLog {
				for _, atom := range molecule.Constituents {
					logPressure -= 2 * float64(atom.Count)
					state.pressure[atom.AtomicNumber] *= float64(float32(1e-2))
				}
			}
			pressure := math.Exp(logPressure / dissociationLogScale)
			for _, atom := range molecule.Constituents {
				z, count := atom.AtomicNumber, float64(atom.Count)
				residual[z] += float64(count * pressure)
				slope[z] += float64(count*count*pressure) / state.pressure[z]
			}
		}

		delta, electronSquared := 0.0, 0.0
		for _, element := range table.Elements {
			z := element.AtomicNumber
			previous := state.pressure[z]
			next := max(dissociationFloor, math.Abs(previous-residual[z]/slope[z]))
			delta += math.Abs(next/previous - 1)
			if table.DampUpdates {
				next = .5 * (next + previous)
			}
			state.pressure[z] = next
			electronSquared += float64(ionization[z] * next)
		}
		nextElectron := math.Sqrt(electronSquared)
		delta += math.Abs((state.electron - nextElectron) / state.electron)
		state.electron = .5 * (nextElectron + state.electron)
		if !finite(delta) || !finite(state.electron) || state.electron <= 0 {
			return fmt.Errorf("non-finite or nonpositive equilibrium iterate")
		}
		if delta <= table.Tolerance {
			return nil
		}
	}
	return fmt.Errorf("equilibrium did not converge within %d updates", table.MaxIterations+1)
}

func initialHydrogenPressure(theta, pg, heliumRatio, ionization, h2Constant float64) (float64, error) {
	var ph float64
	switch {
	case theta < float64(float32(.6)):
		ionPressure := math.Sqrt(ionization*(pg/(1+heliumRatio)+ionization)) - ionization
		ph = ionPressure * ionPressure / ionization
	case pg/h2Constant <= float64(float32(.1)):
		ph = pg / (1 + heliumRatio)
	default:
		ph = .5 * (math.Sqrt(h2Constant*(h2Constant+4*pg/(1+heliumRatio))) - h2Constant)
	}
	u := (1 + 2*heliumRatio) / h2Constant
	q := 1 + heliumRatio
	r := (2 + heliumRatio) * math.Sqrt(ionization)
	x := math.Sqrt(ph)
	for i := 0; i <= 50; i++ {
		x2 := x * x
		quadratic := float64(u*x2) + q
		linear := float64(quadratic*x) + r
		f := float64(linear*x) - pg
		derivative := float64(2*(float64(2*u*x2)+q)*x) + r
		next := x - f/derivative
		if !finite(next) || next <= 0 {
			break
		}
		if math.Abs((x-next)/next) <= float64(float32(5e-3)) {
			return next * next, nil
		}
		x = next
	}
	return 0, fmt.Errorf("preliminary hydrogen pressure did not converge")
}
