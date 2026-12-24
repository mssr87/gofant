package atmosphere

import (
	"context"
	"fmt"
	"sync"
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
	if workers == 1 {
		for i := range targets {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := deliver(i, run(i)); err != nil {
				return err
			}
		}
		return ctx.Err()
	}

	workerContext, stop := context.WithCancel(ctx)
	jobs := make(chan int, workers)
	slots := make([]chan outcome, workers)
	for i := range slots {
		slots[i] = make(chan outcome, 1)
	}
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			for i := range jobs {
				if workerContext.Err() != nil {
					return
				}
				slots[i%workers] <- run(i)
			}
		})
	}
	defer func() {
		stop()
		close(jobs)
		group.Wait()
	}()

	for i := range workers {
		jobs <- i
	}
	for i := range targets {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case result := <-slots[i%workers]:
			if err := deliver(i, result); err != nil {
				return err
			}
		}
		// Reuse the slot only after delivering its prior result. A slow
		// target or output callback cannot build an unbounded result queue.
		if next := i + workers; next < len(targets) {
			jobs <- next
		}
	}
	return ctx.Err()
}
