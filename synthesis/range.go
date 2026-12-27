// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's synthesis_ interval loop and nulbad's spectrum reader.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfant.f90#L264-L329
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/nulbad.f90#L139-L192

package synthesis

import (
	"context"
	"fmt"
	"math"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/internal/hydrogenlines"
	"github.com/mssr87/gofant/internal/ordered"
)

// CalculateSpectrumRange synthesizes a wavelength span in PFANT intervals of
// width intervalWidthAngstrom. The width must be a multiple of the sample
// spacing. Like nulbad's reader, it keeps the later interval's value at each
// shared boundary and returns a uniform wavelength grid.
func CalculateSpectrumRange(model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable,
	span Interval, intervalWidthAngstrom float64, options SpectrumOptions,
) (Spectrum, error) {
	return CalculateSpectrumRangeContext(context.Background(), model, opacity, ionization, span, intervalWidthAngstrom, options, BlockOptions{})
}

// CalculateSpectrumRangeContext is CalculateSpectrumRange with cancellation and
// a worker limit. It uses the same ordering and interval boundary handling.
func CalculateSpectrumRangeContext(ctx context.Context, model atmosphere.Model, opacity atmosphere.Opacity,
	ionization equilibrium.IonizationTable, span Interval, intervalWidthAngstrom float64,
	options SpectrumOptions, execution BlockOptions,
) (Spectrum, error) {
	var result Spectrum
	err := StreamSpectrumBlocks(ctx, model, opacity, ionization, span, intervalWidthAngstrom, options, execution,
		func(index, count int, block Spectrum) error {
			stop := len(block.WavelengthsAngstrom)
			if index+1 < count {
				stop--
			}
			result.WavelengthsAngstrom = append(result.WavelengthsAngstrom, block.WavelengthsAngstrom[:stop]...)
			result.Flux = append(result.Flux, block.Flux[:stop]...)
			result.Continuum = append(result.Continuum, block.Continuum[:stop]...)
			result.Normalized = append(result.Normalized, block.Normalized[:stop]...)
			return nil
		})
	if err != nil {
		return Spectrum{}, err
	}
	for i := range result.WavelengthsAngstrom {
		result.WavelengthsAngstrom[i] = span.StartAngstrom + float64(span.StepAngstrom*float64(i))
	}
	return result, nil
}

// CalculateSpectrumBlocks returns the individual PFANT output blocks.
// A block shares its final wavelength with the next block. The final block
// excludes the extra calculation sample beyond the requested range.
func CalculateSpectrumBlocks(model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable,
	span Interval, intervalWidthAngstrom float64, options SpectrumOptions,
) ([]Spectrum, error) {
	var blocks []Spectrum
	err := StreamSpectrumBlocks(context.Background(), model, opacity, ionization, span, intervalWidthAngstrom, options, BlockOptions{},
		func(_, _ int, block Spectrum) error {
			blocks = append(blocks, block)
			return nil
		})
	if err != nil {
		return nil, err
	}
	return blocks, nil
}

// BlockOptions controls execution of a wavelength span.
type BlockOptions struct {
	// Workers is the maximum number of intervals in flight, including those
	// awaiting delivery. Zero selects one worker.
	Workers int
	// Progress is called with (0, total) before computing intervals and
	// after each successful delivery. Calls are serial and in order.
	// Returning an error stops the run.
	Progress func(completed, total int) error
}

// StreamSpectrumBlocks calls emit in wavelength order with the zero-based
// block index, total block count, and an owned spectrum block. Inputs are
// read-only until the call returns. Cancellation or an error stops delivery;
// an interval already computing can finish before the call returns.
func StreamSpectrumBlocks(ctx context.Context, model atmosphere.Model, opacity atmosphere.Opacity, ionization equilibrium.IonizationTable,
	span Interval, width float64, options SpectrumOptions, execution BlockOptions, emit func(index, count int, block Spectrum) error,
) error {
	if execution.Workers < 0 || emit == nil {
		return fmt.Errorf("synthesis streaming requires a nonnegative worker count and an output callback")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	step, start, end := span.StepAngstrom, span.StartAngstrom, span.EndAngstrom
	samplesPerInterval := width / step
	if !validSynthesisInterval(span) || !finite(samplesPerInterval) || samplesPerInterval < 1 ||
		start+width <= start || math.Abs(samplesPerInterval-math.Round(samplesPerInterval)) > float64(float32(1e-10)) {
		return fmt.Errorf("invalid synthesis range %+v or interval width %g Å", span, width)
	}

	// PFANT counts intervals by successive addition, then calculates each
	// actual start and end directly from its interval index.
	count := 1
	for upper := start + width; upper < end; upper += width {
		count++
		if count > 25000 {
			return fmt.Errorf("synthesis span exceeds PFANT's 25000 interval limit")
		}
	}
	prepared, err := prepareSpectrum(model, opacity, ionization, options)
	if err != nil {
		return err
	}

	var candidates []hydrogen.OpticalDepthProfile
	for i, profile := range hydrogenProfiles(options) {
		if len(profile.WavelengthsAngstrom) == 0 {
			return fmt.Errorf("hydrogen profile %d must supply a reference wavelength", i+1)
		}
		center := profile.WavelengthsAngstrom[0]
		if !finite(center) || center <= 0 {
			return fmt.Errorf("invalid first wavelength for hydrogen profile %d: %g", i+1, center)
		}
		if hydrogenlines.Overlaps(center, start, end) {
			candidates = append(candidates, profile)
		}
	}
	if execution.Progress != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := execution.Progress(0, count); err != nil {
			return fmt.Errorf("report synthesis progress: %w", err)
		}
	}
	type outcome struct {
		block Spectrum
		err   error
	}
	run := func(i int) outcome {
		final := i == count-1
		lower := start + float64(width*float64(i))
		upper := start + float64(width*float64(i+1)) - step + step
		if final {
			upper = end + step
		}
		blockOptions := options
		blockOptions.Hydrogen = nil
		var selected []hydrogen.OpticalDepthProfile
		// Follow PFANT's interval search after filtering against the span.
		const wings = hydrogenlines.WingRadiusAngstrom
		for _, profile := range candidates {
			delta := profile.WavelengthsAngstrom[0] - lower
			if delta != 0 && delta >= -wings && delta <= width+wings {
				selected = append(selected, profile)
			}
		}
		blockOptions.HydrogenProfiles = selected
		block, err := prepared.calculateBlock(lower, upper, step, final, blockOptions, nil)
		if err == nil {
			fillContinuumOnly(&block)
		}
		return outcome{block, err}
	}
	deliver := func(i int, result outcome) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if result.err != nil {
			return fmt.Errorf("synthesis interval %d: %w", i+1, result.err)
		}
		if err := emit(i, count, result.block); err != nil {
			return err
		}
		if execution.Progress != nil {
			if err := execution.Progress(i+1, count); err != nil {
				return fmt.Errorf("report synthesis progress: %w", err)
			}
		}
		return nil
	}
	return ordered.Run(ctx, count, min(max(1, execution.Workers), count), run, deliver)
}
