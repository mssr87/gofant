package atmosphere

import (
	"context"
	"fmt"

	"github.com/mssr87/gofant/internal/ordered"
)

// OpacityBatchOptions controls the number of concurrent targets and their
// interpolation policy.
type OpacityBatchOptions struct {
	// Workers limits the number of targets in flight. Zero selects one worker.
	Workers       int
	Interpolation Options
}

// OpacityResult contains the atmosphere and its opacity on the same depths.
type OpacityResult struct {
	Model     Model
	Opacity   Opacity
	Selection Selection
}

// InterpolateOpacityBatch calls emit with the result of each target in input
// order. At most Workers targets are in flight, including results waiting to
// be emitted. Results already emitted are owned by the caller.
//
// With multiple workers, load must support concurrent calls and provide
// stable data during each interpolation. Each target uses the serial
// InterpolateWithOpacity calculation. The first error in input order or
// cancellation stops delivery. In-progress calls to load cannot be
// interrupted by the batch and finish before this method returns.
func (g Grid) InterpolateOpacityBatch(
	ctx context.Context,
	targets []Parameters,
	options OpacityBatchOptions,
	load func(int) (Opacity, error),
	emit func(int, OpacityResult) error,
) error {
	if options.Workers < 0 {
		return fmt.Errorf("opacity batch worker count must be nonnegative, got %d", options.Workers)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(targets) == 0 {
		return nil
	}
	if load == nil || emit == nil {
		return fmt.Errorf("opacity batch requires a loader and an output callback")
	}

	type outcome struct {
		result OpacityResult
		err    error
	}
	run := func(i int) outcome {
		model, opacity, selection, err := g.InterpolateWithOpacity(targets[i], options.Interpolation, load)
		return outcome{OpacityResult{Model: model, Opacity: opacity, Selection: selection}, err}
	}
	deliver := func(i int, result outcome) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if result.err != nil {
			return fmt.Errorf("interpolate opacity target %d: %w", i, result.err)
		}
		if err := emit(i, result.result); err != nil {
			return fmt.Errorf("emit opacity target %d: %w", i, err)
		}
		return nil
	}

	workers := min(max(1, options.Workers), len(targets))
	return ordered.Run(ctx, len(targets), workers, run, deliver)
}
