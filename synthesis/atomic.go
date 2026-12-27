// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/atomic"
	"github.com/mssr87/gofant/equilibrium"
)

// AtomicOptions supplies the transitions and their per-element input data.
// Partitions and AbundancesPerHydrogen use uppercase element symbols.
// MicroturbulenceKMS supplies one value for the atmosphere or one per layer.
type AtomicOptions struct {
	Transitions           []atomic.Transition
	Partitions            map[string]atomic.PartitionTable
	AbundancesPerHydrogen map[string]float64
	MicroturbulenceKMS    []float64
	// Dissociation is required for selected carbon and oxygen lines.
	Dissociation *equilibrium.DissociationTable
	// AbundanceOffsetDex scales the dissociation table like PFANT's main_afstar.
	// Supply AbundancesPerHydrogen with that offset already applied.
	AbundanceOffsetDex float64
	// WingRadiusOverrideAngstrom replaces every catalog wing radius after
	// minimum adjustment, as PFANT --zinf does. Nil uses catalog radii.
	WingRadiusOverrideAngstrom *float64
}

type atomicIntervalLine struct {
	profile atomic.PreparedLine
	offset  float64
	radius  float64
}

func prepareAtomicLines(model atmosphere.Model, populations []equilibrium.HydrogenPopulation,
	start, guard, step float64, options *AtomicOptions,
	pressures func() (equilibrium.DissociationResult, error),
) ([]atomicIntervalLine, error) {
	if options == nil {
		return nil, nil
	}
	var result []atomicIntervalLine
	var dissociation []equilibrium.DissociationLayer
	elements := make(map[string]atomic.PreparedElement)
	override := options.WingRadiusOverrideAngstrom
	if override != nil && (!finite(*override) || *override < 0) {
		return nil, fmt.Errorf("atomic wing radius override must be finite and nonnegative")
	}
	for i, transition := range options.Transitions {
		wavelength, radius := transition.WavelengthAngstrom, transition.WingRadius()
		if override != nil {
			radius = *override
		}
		if !finite(wavelength) || wavelength <= 0 || !finite(radius) {
			return nil, fmt.Errorf("invalid wavelength or wing radius for atomic transition %d", i)
		}
		if wavelength < start-radius || wavelength > guard+radius {
			continue
		}
		table, haveTable := options.Partitions[transition.Element]
		abundance, haveAbundance := options.AbundancesPerHydrogen[transition.Element]
		useDissociation := transition.Element == "C" || transition.Element == "O"
		if !haveTable || (!haveAbundance && !useDissociation) {
			return nil, fmt.Errorf("missing partition or abundance for %s at %g Å", transition.Element, wavelength)
		}
		if useDissociation && dissociation == nil {
			result, err := pressures()
			if err != nil {
				return nil, err
			}
			dissociation = result.Layers
		}
		element, prepared := elements[transition.Element]
		if !prepared {
			var err error
			element, err = atomic.PrepareElement(model, populations, table, options.MicroturbulenceKMS)
			if err != nil {
				return nil, fmt.Errorf("atomic element %s: %w", transition.Element, err)
			}
			elements[transition.Element] = element
		}
		profile, err := element.PrepareLine(transition, abundance, dissociation)
		if err != nil {
			return nil, fmt.Errorf("atomic transition %s at %g Å: %w", transition.Element, wavelength, err)
		}
		result = append(result, atomicIntervalLine{profile: profile, offset: wavelength - start + step, radius: radius})
	}
	return result, nil
}

// advanceAtomicOpacity preserves PFANT's catalog summation order and its
// successive wavelength-offset subtraction at the wing boundaries.
func advanceAtomicOpacity(dst []float64, lines []atomicIntervalLine, step float64) (active bool) {
	clear(dst)
	for i := range lines {
		line := &lines[i]
		line.offset -= step
		if math.Abs(line.offset) <= line.radius {
			line.profile.AddOpacity(dst, line.offset)
			active = true
		}
	}
	return active
}
