// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's raiehu and pronor.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L759-L1459

package hydrogen

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/internal/numerics"
)

// Transition describes a hydrogen line in PFANT's hmap convention.
type Transition struct {
	LowerLevel, UpperLevel int
	CenterAngstrom         float64
	ExcitationEV           float64
	C1                     float64 // Line-strength coefficient from hmap.
}

// BroadeningLayer supplies layer quantities used in addition to those in the
// atmosphere model. NeutralHydrogenPerCM3 is the number density of neutral
// atomic hydrogen that PFANT obtains from its equilibrium calculation.
type BroadeningLayer struct {
	NeutralHydrogenPerCM3 float64
	MicroturbulenceKMS    float64
}

// BroadeningOptions selects PFANT's broadening settings. Its zero value
// uses the quasistatic Stark profile with resonance damping.
type BroadeningOptions struct {
	DisableResonance bool
	// GriemImpact enables PFANT's impact correction where its validity
	// conditions hold. The other samples use the quasistatic approximation.
	GriemImpact bool
}

// BroadenLine computes coefficients on PFANT's 46 red-side wavelength samples
// using its default quasistatic Stark and resonance/Doppler broadening. The
// supplied broadening layers follow the model's layer order, from the
// outermost layer inward. The result owns its samples and can be passed
// to IntegrateOpticalDepth.
func BroadenLine(model atmosphere.Model, transition Transition, layers []BroadeningLayer) (BroadenedLine, error) {
	return BroadenLineWithOptions(model, transition, layers, BroadeningOptions{})
}

// BroadenLineWithOptions computes a broadened line on PFANT's wavelength grid.
func BroadenLineWithOptions(model atmosphere.Model, transition Transition, layers []BroadeningLayer, options BroadeningOptions) (BroadenedLine, error) {
	if len(layers) == 0 || len(layers) != len(model.Layers) {
		return BroadenedLine{}, fmt.Errorf("expected one broadening input per atmosphere layer")
	}
	if transition.LowerLevel < 1 || transition.UpperLevel <= transition.LowerLevel ||
		!finite(transition.CenterAngstrom) || transition.CenterAngstrom <= 0 ||
		!finite(transition.C1) || transition.C1 <= 0 ||
		!finite(transition.ExcitationEV) || transition.ExcitationEV < 0 {
		return BroadenedLine{}, fmt.Errorf("invalid hydrogen transition")
	}

	offsets32 := [starkSamples]float32{
		0, 0.01, 0.02, 0.03, 0.04, 0.05, 0.06, 0.08, 0.1, 0.125, 0.15, 0.175,
		0.20, 0.25, 0.30, 0.35, 0.40, 0.50, 0.60, 0.70, 0.80, 0.90, 1, 1.1, 1.2, 1.3,
		1.4, 1.5, 1.6, 1.8, 2, 2.5, 3, 3.5, 4, 4.5, 5, 7.5, 10, 12.5,
		15, 17.5, 20, 25, 30, 35,
	}
	waves := len(offsets32)
	line := BroadenedLine{
		CenterAngstrom: transition.CenterAngstrom, LowerLevel: transition.LowerLevel, ExcitationEV: transition.ExcitationEV,
		OffsetsAngstrom: make([]float64, waves),
		Absorption:      make([]float64, len(layers)*waves),
	}
	for i, offset := range offsets32 {
		line.OffsetsAngstrom[i] = float64(offset)
	}

	kernel := newResonanceKernel()
	upper := float64(transition.UpperLevel)
	regimeDenominator := upper * upper
	for i, layer := range model.Layers {
		stark, err := prepareStark(line.OffsetsAngstrom, transition, layer, layers[i], regimeDenominator, options.GriemImpact)
		if err != nil {
			return BroadenedLine{}, fmt.Errorf("prepare Stark profile at layer %d: %w", i, err)
		}
		dst := line.Absorption[i*waves : (i+1)*waves]
		if options.DisableResonance {
			err = convolveDoppler(dst, line.OffsetsAngstrom, &stark, options.GriemImpact)
		} else {
			err = kernel.convolveResonance(dst, line.OffsetsAngstrom, stark.normalized[:], stark.damping, stark.width)
			// raiehu overwrites b2 with the Doppler grid's upper refinement
			// limit. The next layer uses it in its Stark regime calculation.
			regimeDenominator = 2 * stark.width
		}
		if err != nil {
			return BroadenedLine{}, fmt.Errorf("broaden hydrogen line at layer %d: %w", i, err)
		}
	}
	return line, nil
}

const starkSamples = 46

type starkProfile struct {
	raw, normalized, alpha       [starkSamples]float64
	damping, width, alphaDoppler float64
}

// prepareStark produces a profile and its normalization on PFANT's fixed grid.
func prepareStark(offsets []float64, transition Transition, layer atmosphere.Layer, inputs BroadeningLayer, regimeDenominator float64, griem bool) (starkProfile, error) {
	theta, electronPressure := layer.Theta, layer.ElectronPressure
	if !finite(theta) || theta <= 0 || !finite(electronPressure) || electronPressure <= 0 ||
		!finite(inputs.NeutralHydrogenPerCM3) || inputs.NeutralHydrogenPerCM3 < 0 ||
		!finite(inputs.MicroturbulenceKMS) || inputs.MicroturbulenceKMS < 0 {
		return starkProfile{}, fmt.Errorf("invalid atmospheric layer or broadening inputs")
	}

	lower, upper := float64(transition.LowerLevel), float64(transition.UpperLevel)
	a2, b2 := lower*lower, upper*upper
	cl2 := transition.CenterAngstrom * transition.CenterAngstrom
	cab := float64(float32(5.5e-5)) * ((b2 * a2) * (b2 * a2)) / (b2 - a2)
	ct := starkWingCoefficient(transition.LowerLevel, transition.UpperLevel, cab)
	const (
		twoThirds                 = float64(float32(0.6666667))
		oneSixth                  = float64(float32(0.1666667))
		ionsAndElectronsField     = 0x1.965feap+0 // binary32 2**0.6666667
		ionsAndElectronsScreening = 0x1.1f59acp+0 // binary32 2**0.1666667
	)
	degrees := float64(float32(5040.39)) / theta
	electrons := theta * math.Exp(float64(float32(2.3026))*math.Log10(electronPressure)) / float64(float32(6.9952e-13))
	field := float64(float32(1.2532e-9)) * math.Pow(electrons, twoThirds)
	strength := float64(float32(1e8)) * transition.C1 / field
	microturbulence := inputs.MicroturbulenceKMS * 1e5
	const thermal = 2 * float64(float32(1.38e-16)) / float64(float32(1.673e-24))
	alphaDoppler := transition.CenterAngstrom * math.Sqrt(float64(thermal*degrees)+float64(microturbulence*microturbulence)) /
		(field * float64(float32(2.9978e10)))
	width := alphaDoppler * field
	damping := float64(float32(1.5127e-27)) * inputs.NeutralHydrogenPerCM3 * cl2 / width
	electronSixth := math.Pow(electrons, oneSixth)
	screening := float64(float32(0.0898)) * electronSixth * math.Pow(degrees, -0.5)
	ionElectronLimit := cl2 * float64(float32(0.3503192e-4)) / (regimeDenominator * theta)
	ionLimit := float64(float32(2.9953e-15)) * cl2 * math.Sqrt(electrons)
	logLimitRatio := math.Log10(ionElectronLimit / ionLimit)

	betaGrid := [...]float64{0, 0.5, 1, 1.5, 2, 2.5, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 16, 18, 20}
	result := starkProfile{damping: damping, width: width, alphaDoppler: alphaDoppler}
	alpha, profile := result.alpha[:], result.raw[:]
	var table [20]float64
	tableReady := false
	loadTable := func(adjustedScreening, offset float64) error {
		if !finite(adjustedScreening) || adjustedScreening > float64(float32(0.8)) {
			return fmt.Errorf("Stark screening parameter %g outside PFANT's table at offset %g", adjustedScreening, offset)
		}
		if !tableReady {
			table = sampleStarkTable(transition.LowerLevel, transition.UpperLevel, adjustedScreening)
			tableReady = true
		}
		return nil
	}
	var impact impactParameters
	if griem {
		impact = prepareImpact(a2, b2, lower, upper, regimeDenominator, cl2, degrees, electrons, electronSixth, field, cab, ionElectronLimit, logLimitRatio)
	}
	for i, offset := range offsets {
		unscaledAlpha := offset / field
		beta := unscaledAlpha / cab
		if griem && impact.enabled && (offset < impact.transitionLimit || impact.validInWing) {
			value, alphaValue, err := impact.evaluate(transition.LowerLevel, offset, unscaledAlpha, beta, cab, ct,
				ionElectronLimit, ionLimit, screening, betaGrid[:], &table, loadTable)
			if err != nil {
				return starkProfile{}, err
			}
			alpha[i], profile[i] = alphaValue, strength*value
			continue
		}
		fieldScale, wingScale := 1.0, 1.0
		screeningFactor := 1.0
		switch {
		case offset >= ionElectronLimit:
			fieldScale = ionsAndElectronsField
			screeningFactor = ionsAndElectronsScreening
			wingScale = 2
		case offset >= ionLimit:
			correction := 2 + math.Log10(offset/ionElectronLimit)/logLimitRatio
			fieldScale = math.Pow(correction, twoThirds)
			screeningFactor = math.Pow(correction, oneSixth)
			wingScale = 2
		}
		alpha[i] = unscaledAlpha / fieldScale
		beta /= fieldScale
		if beta > 20 {
			profile[i] = strength * (wingScale * (ct / math.Pow(unscaledAlpha, 2.5)))
			continue
		}

		adjustedScreening := screening * screeningFactor
		// PFANT reuses the first table sampled in the layer even when the
		// screening factor changes in a later regime.
		if err := loadTable(adjustedScreening, offset); err != nil {
			return starkProfile{}, err
		}
		value := numerics.QuadraticSample(betaGrid[:], table[:], beta)
		profile[i] = strength * ((value / fieldScale) / cab)
	}

	normalization := strength / (2 * integrateStarkGrid(alpha, profile))
	if !finite(normalization) || normalization <= 0 {
		return starkProfile{}, fmt.Errorf("invalid Stark profile normalization")
	}
	for i, value := range profile {
		result.normalized[i] = value * normalization
	}
	return result, nil
}

func integrateStarkGrid(x, y []float64) float64 {
	ends := [...]int{7, 9, 13, 17, 29, 31, 37, 43, starkSamples}
	sum := 0.0
	first := 0
	for _, end := range ends {
		spacing := x[first+1] - x[first]
		segment := y[first] + y[end-1] + float64(4*y[end-2])
		for j := first + 1; j < end-3; j += 2 {
			segment = segment + float64(4*y[j]) + float64(2*y[j+1])
		}
		sum += float64(segment*spacing) / 3
		first = end - 1
	}
	return sum
}

func starkWingCoefficient(lower, upper int, cab float64) float64 {
	switch {
	case lower == 1 && upper == 2:
		return float64(float32(3.4e-6))
	case lower == 1 && upper == 3:
		return float64(float32(1.78e-5))
	case lower == 2 && upper == 3:
		return float64(float32(1.3e-3))
	case lower == 2 && upper == 4:
		return float64(float32(3.57e-3))
	case lower == 2 && upper == 5:
		return float64(float32(6.0e-3))
	case lower == 2 && upper == 6:
		return float64(float32(9.81e-3))
	default:
		return float64(float32(1.496)) * math.Pow(cab, 1.5)
	}
}
