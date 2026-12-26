// Package ordered runs indexed work with bounded concurrency and ordered delivery.
package ordered

import (
	"context"
	"sync"
)

// Run keeps at most workers items in flight. Workers must be positive and
// cannot exceed count, except for a serial run. The caller owns error formatting.
func Run[T any](ctx context.Context, count, workers int, run func(int) T, deliver func(int, T) error) error {
	if workers == 1 {
		for i := range count {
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
	slots := make([]chan T, workers)
	for i := range slots {
		slots[i] = make(chan T, 1)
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
	for i := range count {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case result := <-slots[i%workers]:
			if err := deliver(i, result); err != nil {
				return err
			}
		}
		// Reuse a slot only after its previous result has been delivered.
		if next := i + workers; next < count {
			jobs <- next
		}
	}
	return ctx.Err()
}
