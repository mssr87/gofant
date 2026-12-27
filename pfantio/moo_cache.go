// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"container/list"
	"sync"

	"github.com/mssr87/gofant/atmosphere"
)

// CachedOpacityLoader returns a loader for this grid that retains up to
// maxBytes of encoded opacity records, evicting the least recently used
// record first. Budgets smaller than one record use ReadOpacity directly.
// The limit excludes in-progress reads, decoded results, and cache metadata.
//
// Concurrent requests for the same record share one source read. Failed
// reads can be retried. Each call returns independently owned opacity slices,
// as ReadOpacity does. Reuse the returned loader across targets and keep the
// source readable and pinned to the same version for the loader's lifetime.
func (g *MOOGrid) CachedOpacityLoader(maxBytes int64) func(int) (atmosphere.Opacity, error) {
	if maxBytes < mooOpacityRecordSize || g.count == 0 {
		return g.ReadOpacity
	}
	capacity := int(min(int64(g.count), maxBytes/mooOpacityRecordSize))

	var mu sync.Mutex
	var recent list.List
	entries := make(map[int]*mooOpacityCacheEntry)
	return func(index int) (atmosphere.Opacity, error) {
		mu.Lock()
		if entry, ok := entries[index]; ok {
			if entry.position != nil {
				recent.MoveToFront(entry.position)
			}
			mu.Unlock()
			<-entry.ready
			if entry.err != nil {
				return atmosphere.Opacity{}, entry.err
			}
			return decodeMOOOpacity(entry.data), nil
		}

		entry := &mooOpacityCacheEntry{ready: make(chan struct{})}
		entries[index] = entry
		mu.Unlock()

		entry.data, entry.err = g.readOpacityRecord(index)

		mu.Lock()
		if entry.err != nil {
			delete(entries, index)
		} else {
			entry.position = recent.PushFront(index)
			if recent.Len() > capacity {
				oldest := recent.Back()
				delete(entries, oldest.Value.(int))
				recent.Remove(oldest)
			}
		}
		close(entry.ready)
		mu.Unlock()

		if entry.err != nil {
			return atmosphere.Opacity{}, entry.err
		}
		return decodeMOOOpacity(entry.data), nil
	}
}

type mooOpacityCacheEntry struct {
	// Closing ready publishes data and err to callers sharing a read.
	ready    chan struct{}
	data     []byte
	err      error
	position *list.Element
}
