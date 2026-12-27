package hydrogen

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/continuum"
	"github.com/mssr87/gofant/equilibrium"
)

// ProfileOptions controls the default hydro2 calculation.
type ProfileOptions struct {
	// MicroturbulenceKMS contains one uniform velocity or one velocity per
	// atmosphere layer in model order.
	MicroturbulenceKMS []float64
	// AbundanceDivisor overrides equilibrium.PFANTAbundanceDivisor when nonzero.
	AbundanceDivisor float64
	// MetallicityDex overrides the model's FeH for the hydrogen equilibrium
	// calculation, as hydro2 does when main.dat supplies a different value.
	MetallicityDex *float64
	// Workers limits concurrent transitions. Zero selects one worker.
	Workers int
	// Broadening selects the Stark and Doppler calculation.
	Broadening BroadeningOptions
}

// CalculateProfiles computes optical-depth profiles in transition order.
// It computes the neutral hydrogen density once for the atmosphere and reuses
// it for all transitions. Each result owns its data.
func CalculateProfiles(model atmosphere.Model, table equilibrium.IonizationTable, transitions []Transition, options ProfileOptions) ([]OpticalDepthProfile, error) {
	return calculateProfiles(model, table, transitions, options, FluxOptions{}, nil)
}

// CalculateProfilesWithFlux returns model profiles and flux diagnostics in
// transition order. It prepares the atmosphere once and uses the same
// worker limit as CalculateProfiles.
func CalculateProfilesWithFlux(model atmosphere.Model, table equilibrium.IonizationTable, transitions []Transition,
	options ProfileOptions, fluxOptions FluxOptions,
) ([]OpticalDepthProfile, []FluxProfile, error) {
	flux := make([]FluxProfile, len(transitions))
	profiles, err := calculateProfiles(model, table, transitions, options, fluxOptions, flux)
	if err != nil {
		return nil, nil, err
	}
	return profiles, flux, nil
}

func calculateProfiles(model atmosphere.Model, table equilibrium.IonizationTable, transitions []Transition,
	options ProfileOptions, fluxOptions FluxOptions, flux []FluxProfile,
) ([]OpticalDepthProfile, error) {
	if options.Workers < 0 {
		return nil, fmt.Errorf("hydrogen profile worker count must be nonnegative, got %d", options.Workers)
	}
	if len(transitions) == 0 {
		return nil, nil
	}
	if len(model.Layers) < 4 {
		return nil, fmt.Errorf("hydrogen profiles require at least four atmosphere layers")
	}
	velocities := options.MicroturbulenceKMS
	if len(velocities) != 1 && len(velocities) != len(model.Layers) {
		return nil, fmt.Errorf("expected one microturbulence velocity or one per atmosphere layer")
	}
	for i, velocity := range velocities {
		if !finite(velocity) || velocity < 0 {
			return nil, fmt.Errorf("invalid microturbulence velocity at index %d", i)
		}
	}
	divisor := options.AbundanceDivisor
	if divisor == 0 {
		divisor = equilibrium.PFANTAbundanceDivisor
	}
	compositionModel := model
	if options.MetallicityDex != nil {
		compositionModel.FeH = *options.MetallicityDex
	}
	populations, err := equilibrium.HydrogenPopulations(compositionModel, table, divisor)
	if err != nil {
		return nil, fmt.Errorf("hydrogen equilibrium: %w", err)
	}
	layers := make([]BroadeningLayer, len(populations))
	for i, value := range populations {
		layers[i] = BroadeningLayer{
			NeutralHydrogenPerCM3: value.NeutralHydrogen,
			MicroturbulenceKMS:    velocities[min(i, len(velocities)-1)],
		}
	}

	profiles := make([]OpticalDepthProfile, len(transitions))
	calculate := func(i int) error {
		line, err := BroadenLineWithOptions(model, transitions[i], layers, options.Broadening)
		if err != nil {
			return fmt.Errorf("broaden transition %d: %w", i, err)
		}
		profiles[i], err = IntegrateOpticalDepth(model, line)
		if err != nil {
			return fmt.Errorf("integrate transition %d: %w", i, err)
		}
		if flux != nil {
			opacity, err := continuum.Hydro2Opacity(model, populations, transitions[i].CenterAngstrom)
			if err != nil {
				return fmt.Errorf("calculate continuum for transition %d: %w", i, err)
			}
			flux[i], err = CalculateFlux(model, profiles[i], opacity, fluxOptions)
			if err != nil {
				return fmt.Errorf("calculate flux for transition %d: %w", i, err)
			}
		}
		return nil
	}
	workers := min(max(1, options.Workers), len(transitions))
	if workers == 1 {
		for i := range transitions {
			if err := calculate(i); err != nil {
				return nil, err
			}
		}
		return profiles, nil
	}

	var next atomic.Int64
	var wg sync.WaitGroup
	failures := make([]error, len(transitions))
	for range workers {
		wg.Go(func() {
			for {
				i := int(next.Add(1) - 1)
				if i >= len(transitions) {
					return
				}
				if err := calculate(i); err != nil {
					failures[i] = err
					return
				}
			}
		})
	}
	wg.Wait()
	// Indices are claimed in order, including when multiple transitions
	// fail. Report the same first failure as a serial calculation.
	for _, err := range failures {
		if err != nil {
			return nil, err
		}
	}
	return profiles, nil
}
