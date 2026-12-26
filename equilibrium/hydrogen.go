// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's abonio, sahath, and ionipe routines.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L705-L748
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L6821-L6902
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L7359-L7427

// Package equilibrium calculates atmospheric species populations.
package equilibrium

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
)

// PFANTAbundanceDivisor is the default value of PFANT's hydro2 --zph option.
const PFANTAbundanceDivisor = 12

// IonizationTable describes the composition and ionization data used by PFANT.
type IonizationTable struct {
	HeliumPerHydrogen float64
	// MetalsPerHydrogen is the total metal abundance in the input table.
	// PFANT synthesis scales it by the model metallicity.
	MetalsPerHydrogen float64
	Metals            []Metal
}

// Metal contains one element heavier than helium in the reference composition.
// LogAbundance is the base-10 abundance on the input table's scale.
type Metal struct {
	LogAbundance float64
	AtomicMass   float64
	Ionization   []IonizationStage
}

// IonizationStage gives the energy and base-10 log of the partition-function
// factor for one successive ionization step, starting from the neutral atom.
type IonizationStage struct {
	EnergyEV           float64
	LogPartitionFactor float64
}

// NeutralHydrogen returns neutral atomic hydrogen number densities in cm⁻³,
// in atmosphere layer order. It uses hydro2's equilibrium equations and an
// independent composition for each call. The abundance divisor is normally
// PFANTAbundanceDivisor. Use the atmosphere's FeH and AlphaFe for its adopted
// composition. The same result can be used at every wavelength.
func NeutralHydrogen(model atmosphere.Model, table IonizationTable, abundanceDivisor float64) ([]float64, error) {
	populations, err := HydrogenPopulations(model, table, abundanceDivisor)
	if err != nil {
		return nil, err
	}
	density := make([]float64, len(populations))
	for i, layer := range populations {
		density[i] = layer.NeutralHydrogen
	}
	return density, nil
}

// HydrogenPopulation is the composition needed by hydro2's continuum
// calculation. Number densities are per cm³ and electron pressure is in CGS.
type HydrogenPopulation struct {
	NeutralHydrogen, IonizedHydrogen, NegativeHydrogen, MolecularHydrogen float64
	NeutralHelium, IonizedHelium, HydrogenNuclei, ElectronPressure        float64
}

// HydrogenPopulations computes the hydrogen and helium species used by both
// line broadening and continuum opacity, in atmosphere layer order.
func HydrogenPopulations(model atmosphere.Model, table IonizationTable, abundanceDivisor float64) ([]HydrogenPopulation, error) {
	if !finite(abundanceDivisor) || abundanceDivisor <= 0 || !finite(model.AlphaFe) {
		return nil, fmt.Errorf("invalid atmospheric composition or abundance divisor")
	}
	return hydrogenPopulations(model, table, abundanceDivisor, true)
}

// SynthesisPopulations computes the PFANT absoru_ populations for synthesis.
// PFANT uses the atmosphere's helium abundance, the table's total metal
// abundance scaled by FeH, and the original relative metal abundances.
func SynthesisPopulations(model atmosphere.Model, table IonizationTable) ([]HydrogenPopulation, error) {
	if !finite(table.MetalsPerHydrogen) || table.MetalsPerHydrogen < 0 {
		return nil, fmt.Errorf("invalid total metal abundance in ionization table")
	}
	return hydrogenPopulations(model, table, 0, false)
}

func hydrogenPopulations(model atmosphere.Model, table IonizationTable, abundanceDivisor float64, hydro2 bool) ([]HydrogenPopulation, error) {
	heliumPerHydrogen := model.HeliumAbundance
	enhancement := 1.0
	if hydro2 {
		heliumPerHydrogen = table.HeliumPerHydrogen
		enhancement = math.Pow(10, model.AlphaFe)
	}
	if len(model.Layers) == 0 || len(table.Metals) == 0 || !finite(heliumPerHydrogen) ||
		heliumPerHydrogen < 0 || !finite(model.FeH) {
		return nil, fmt.Errorf("invalid atmospheric composition or ionization table")
	}

	weights := make([]float64, len(table.Metals))
	sum := 0.0
	for i, metal := range table.Metals {
		if !finite(metal.LogAbundance) || !finite(metal.AtomicMass) || metal.AtomicMass <= 0 {
			return nil, fmt.Errorf("invalid composition for metal %d", i)
		}
		for j, stage := range metal.Ionization {
			if !finite(stage.EnergyEV) || stage.EnergyEV < 0 || !finite(stage.LogPartitionFactor) {
				return nil, fmt.Errorf("invalid ionization data for metal %d, stage %d", i, j)
			}
		}
		weight := math.Pow(10, metal.LogAbundance)
		if hydro2 && alphaElement(metal.AtomicMass) {
			weight *= enhancement
		}
		weights[i] = weight
		sum += weight
	}
	if !finite(sum) || sum <= 0 {
		return nil, fmt.Errorf("invalid total metal abundance")
	}

	metalsPerHydrogen := table.MetalsPerHydrogen
	if hydro2 {
		metalsPerHydrogen = sum / abundanceDivisor
	}
	metalsPerHydrogen *= math.Pow(10, model.FeH)
	hydrogenFraction := 1 / (1 + metalsPerHydrogen + heliumPerHydrogen)
	heliumFraction := hydrogenFraction * heliumPerHydrogen
	metalFraction := hydrogenFraction * metalsPerHydrogen

	populations := make([]HydrogenPopulation, len(model.Layers))
	secondHeliumIonization := 0.0
	for i, layer := range model.Layers {
		if !finite(layer.Theta) || layer.Theta <= 0 || !finite(layer.ElectronPressure) || layer.ElectronPressure <= 0 {
			return nil, fmt.Errorf("invalid temperature or electron pressure at layer %d", i)
		}
		populations[i], secondHeliumIonization = neutralLayer(layer, table.Metals, weights, sum,
			hydrogenFraction, heliumFraction, metalFraction, secondHeliumIonization, hydro2)
		if !finite(populations[i].NeutralHydrogen) || populations[i].NeutralHydrogen <= 0 {
			return nil, fmt.Errorf("invalid neutral hydrogen density at layer %d", i)
		}
	}
	return populations, nil
}

func alphaElement(mass float64) bool {
	for _, alphaMass := range [...]float32{16, 20.2, 24.3, 27, 28, 32, 40} {
		if math.Abs(mass-float64(alphaMass)) < float64(float32(0.3)) {
			return true
		}
	}
	return false
}

// neutralLayer retains the accumulated second helium ionization term because
// the pinned hydro2 routine tests the prior layer's value for its H cutoff.
func neutralLayer(layer atmosphere.Layer, metals []Metal, weights []float64, abundanceSum,
	hydrogenFraction, heliumFraction, metalFraction, previousHeliumIonization float64, hydro2 bool,
) (population HydrogenPopulation, secondHeliumIonization float64) {
	const ln10 = float64(float32(2.302585))
	theta := layer.Theta
	pressure := math.Exp(math.Log10(layer.ElectronPressure) * ln10)
	temperatureLog := 2.5 * math.Log(float64(float32(5040.39))/theta)
	ionizationBase := temperatureLog - float64(float32(1.098794))
	cutoff := 100.0
	if hydro2 {
		cutoff = 38
	}
	metalCharge := 0.0
	for i, metal := range metals {
		relativePopulation, chargeSum, populationSum := 1.0, 0.0, 0.0
		for j, stage := range metal.Ionization {
			energy := stage.EnergyEV * ln10
			partition := stage.LogPartitionFactor * ln10
			exponent := float64(theta*energy) - partition - ionizationBase
			if exponent >= cutoff || relativePopulation <= 0 {
				break
			}
			relativePopulation *= math.Exp(-exponent) / pressure
			chargeSum += float64(float64(j+1) * relativePopulation)
			populationSum += relativePopulation
		}
		charge := chargeSum / (1 + populationSum)
		metalCharge += float64((weights[i] / abundanceSum) * charge)
	}

	hydrogenIonization := 0.0
	if !hydro2 || previousHeliumIonization < 38 {
		hydrogenIonization = math.Exp(-(float64(float64(float32(31.30364))*theta) - ionizationBase))
	}
	secondHeliumExponent := float64(float64(float32(125.2675))*theta) - ionizationBase
	if secondHeliumExponent < cutoff {
		secondHeliumIonization = math.Exp(-secondHeliumExponent)
	}
	attachmentBase := temperatureLog + float64(float32(0.2875929))
	negativeHydrogen := 0.0
	if exponent := float64(float64(float32(-1.720031))*theta) + attachmentBase; !hydro2 || exponent > -38 {
		negativeHydrogen = math.Exp(exponent)
	}
	firstHeliumIonization := 0.0
	if exponent := float64(float64(float32(-56.59754))*theta) + attachmentBase; !hydro2 || exponent > -38 {
		firstHeliumIonization = math.Exp(exponent)
	}

	inverseMolecularIon, inverseMolecular, inverseNegativeHydrogen := 0.0, 0.0, 0.0
	if theta >= 0.25 {
		cubic := func(a, b, c, d float32) float64 {
			value := float64(float64(a)*theta) + float64(b)
			value = float64(value*theta) + float64(c)
			return math.Exp(float64(value*theta) + float64(d))
		}
		inverseMolecularIon = 1 / cubic(5.708280e-2, -1.823574e-1, -6.434060, 25.80507)
		inverseMolecular = 1 / cubic(-7.526612e-3, 1.293852e-1, -11.34061, 28.85946)
		inverseNegativeHydrogen = 1 / negativeHydrogen
	}

	ionRatio := hydrogenIonization / pressure
	molecularIon := ionRatio * inverseMolecularIon
	negativeRatio := pressure * inverseNegativeHydrogen
	otherCharge := (heliumFraction * firstHeliumIonization * (pressure + 2*secondHeliumIonization)) /
		(float64((pressure+firstHeliumIonization)*pressure) + float64(firstHeliumIonization*secondHeliumIonization))
	otherCharge += float64(metalFraction * metalCharge)
	a := float64(hydrogenFraction*molecularIon) + 2*(inverseMolecular+molecularIon)*otherCharge
	b := float64(hydrogenFraction*(ionRatio-negativeRatio)) + float64((1+ionRatio+negativeRatio)*otherCharge)
	neutralPressure := 2 * hydrogenFraction * pressure / (b + math.Sqrt(float64(b*b)+float64(4*a*hydrogenFraction*pressure)))
	neutral := neutralPressure / (float64(float32(6.956948e-13)) / theta)
	molecular := float64(neutralPressure*inverseMolecular) * neutral
	negative := neutral * negativeRatio
	ionized := neutral * ionRatio
	molecularIonized := float64(ionized*neutralPressure) * inverseMolecularIon
	total := 2*(molecular+molecularIonized) + (negative + neutral + ionized)
	firstHeliumRatio := firstHeliumIonization / pressure
	secondHeliumRatio := secondHeliumIonization * firstHeliumRatio / pressure
	neutralHelium := heliumFraction * (total / hydrogenFraction) / (1 + firstHeliumRatio + secondHeliumRatio)
	return HydrogenPopulation{
		NeutralHydrogen: neutral, IonizedHydrogen: ionized, NegativeHydrogen: negative,
		MolecularHydrogen: molecular, NeutralHelium: neutralHelium, IonizedHelium: neutralHelium * firstHeliumRatio,
		HydrogenNuclei: total, ElectronPressure: pressure,
	}, secondHeliumIonization
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
