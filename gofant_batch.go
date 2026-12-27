// SPDX-License-Identifier: GPL-3.0-or-later

package gofant

import (
	"context"
	"fmt"

	"github.com/mssr87/gofant/internal/ordered"
)

// BatchOptions controls concurrency across a set of spectral synthesis runs.
type BatchOptions struct {
	// Workers is the total stage worker budget across targets. Zero selects one.
	Workers int
	// ConcurrentTargets bounds the number of targets in flight, including results
	// waiting for delivery. Zero allows up to one target per worker. Use one to
	// give the full budget to each target in turn.
	ConcurrentTargets int
}

// RunBatch runs each target with shared inputs and calls emit with its zero-based
// index and owned result, serially and in input order. The batch divides its
// worker budget among targets in flight. A positive RunOptions.Workers further
// caps that target's share, and zero uses the assigned share.
//
// Keep inputs and run options read-only until RunBatch returns. With multiple
// targets in flight, LoadOpacity and each target's Progress callback may run
// concurrently with callbacks for other targets and with emit.
//
// The first run error in input order, an emit error, or context cancellation
// stops delivery. Work already in progress can finish before RunBatch returns.
func (inputs Inputs) RunBatch(ctx context.Context, runs []RunOptions, options BatchOptions, emit func(int, Result) error) error {
	if options.Workers < 0 || options.ConcurrentTargets < 0 {
		return fmt.Errorf("batch worker and concurrent target limits must be nonnegative")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(runs) == 0 {
		return nil
	}
	if emit == nil {
		return fmt.Errorf("synthesis batch requires an output callback")
	}

	budget := max(1, options.Workers)
	targets := min(budget, len(runs))
	if options.ConcurrentTargets > 0 {
		targets = min(targets, options.ConcurrentTargets)
	}
	workersPerTarget, extraWorkers := budget/targets, budget%targets
	batchContext, cancel := context.WithCancel(ctx)
	defer cancel()

	type outcome struct {
		result Result
		err    error
	}
	return ordered.Run(batchContext, len(runs), targets, func(i int) outcome {
		run := runs[i]
		share := workersPerTarget
		// ordered.Run reuses each slot only after its prior result is delivered.
		if i%targets < extraWorkers {
			share++
		}
		if run.Workers == 0 || run.Workers > share {
			run.Workers = share
		}
		result, err := inputs.Run(batchContext, run)
		return outcome{result: result, err: err}
	}, func(i int, got outcome) error {
		if err := batchContext.Err(); err != nil {
			return err
		}
		if got.err != nil {
			cancel()
			return fmt.Errorf("run synthesis target %d: %w", i, got.err)
		}
		if err := emit(i, got.result); err != nil {
			cancel()
			return fmt.Errorf("emit synthesis target %d: %w", i, err)
		}
		return nil
	})
}
