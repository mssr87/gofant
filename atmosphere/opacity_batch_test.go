package atmosphere

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestInterpolateOpacityBatchWorkerLimitAndOrder(t *testing.T) {
	grid, targets, opacity := opacityBatchFixture(t)
	for _, workers := range []int{0, 2, 4, 8} {
		t.Run(fmt.Sprintf("workers-%d", workers), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()

			limit := int32(min(max(1, workers), len(targets)))
			var loads atomic.Int32
			allStarted := make(chan struct{})
			load := func(_ int) (Opacity, error) {
				n := loads.Add(1)
				if n == limit {
					close(allStarted)
				}
				select {
				case <-allStarted:
					return opacity, nil
				case <-ctx.Done():
					return Opacity{}, ctx.Err()
				}
			}

			emitted := 0
			err := grid.InterpolateOpacityBatch(ctx, targets, OpacityBatchOptions{Workers: workers}, load,
				func(index int, result OpacityResult) error {
					if got := loads.Load(); emitted == 0 && got != limit {
						return fmt.Errorf("started %d targets before the first result, want %d", got, limit)
					}
					if index != emitted || result.Model.Parameters != targets[emitted] {
						return fmt.Errorf("out-of-order result %d at position %d", index, emitted)
					}
					if !slices.Equal(result.Opacity.Absorption, opacity.Absorption) {
						return fmt.Errorf("target %d changed the opacity", index)
					}
					emitted++
					return nil
				})
			if err != nil {
				t.Fatal(err)
			}
			if emitted != len(targets) {
				t.Fatalf("emitted %d targets, want %d", emitted, len(targets))
			}
		})
	}
}

func TestInterpolateOpacityBatchStopsOnError(t *testing.T) {
	grid, targets, opacity := opacityBatchFixture(t)
	failure := errors.New("output stopped")
	var loads atomic.Int32
	load := func(_ int) (Opacity, error) {
		loads.Add(1)
		return opacity, nil
	}
	emitted := 0
	err := grid.InterpolateOpacityBatch(t.Context(), targets, OpacityBatchOptions{Workers: 2}, load,
		func(_ int, _ OpacityResult) error {
			emitted++
			return failure
		})
	if !errors.Is(err, failure) || emitted != 1 || loads.Load() > 2 {
		t.Fatalf("got error %v, %d emitted and %d loaded; want output error after one result and at most two loads", err, emitted, loads.Load())
	}
}

func TestInterpolateOpacityBatchReturnsTargetErrorInOrder(t *testing.T) {
	grid, targets, opacity := opacityBatchFixture(t)
	targets[1].LogGravityCGS = 3
	var emitted []int
	err := grid.InterpolateOpacityBatch(t.Context(), targets, OpacityBatchOptions{Workers: 4},
		func(int) (Opacity, error) { return opacity, nil },
		func(index int, _ OpacityResult) error {
			emitted = append(emitted, index)
			return nil
		})
	if err == nil || !strings.Contains(err.Error(), "target 1") || !slices.Equal(emitted, []int{0}) {
		t.Fatalf("got error %v and emitted %v; want target 1 error after emitting target 0", err, emitted)
	}
}

func TestInterpolateOpacityBatchHonorsCancellation(t *testing.T) {
	grid, targets, opacity := opacityBatchFixture(t)
	for _, workers := range []int{0, 2} {
		t.Run(fmt.Sprintf("workers-%d", workers), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			emitted := 0
			err := grid.InterpolateOpacityBatch(ctx, targets, OpacityBatchOptions{Workers: workers},
				func(int) (Opacity, error) { return opacity, nil },
				func(_ int, _ OpacityResult) error {
					emitted++
					cancel()
					return nil
				})
			if !errors.Is(err, context.Canceled) || emitted != 1 {
				t.Fatalf("got error %v and %d emitted; want cancellation after one result", err, emitted)
			}
		})
	}
}

func opacityBatchFixture(t *testing.T) (Grid, []Parameters, Opacity) {
	t.Helper()
	model := depthModel(2, -2)
	grid, err := NewGrid([]Model{model})
	if err != nil {
		t.Fatal(err)
	}
	targets := make([]Parameters, 6)
	for i := range targets {
		targets[i] = model.Parameters
		targets[i].TemperatureK += float64(i) * 1e-6
	}
	opacity := Opacity{
		StandardWavelengthAngstrom: 5000,
		WavelengthsAngstrom:        []float64{4000, 5000},
		StandardOpacity:            []float64{2},
		Absorption:                 []float64{1, 2},
		Scattering:                 []float64{3, 4},
	}
	return grid, targets, opacity
}
