// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bytes"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestCachedMOOOpacityEvictionAndOwnership(t *testing.T) {
	data := makeOpacityTestGrid(t)
	reader := &countingReaderAt{Reader: bytes.NewReader(data)}
	grid, err := ReadMOOGrid(reader, int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	want, err := grid.ReadOpacity(0)
	if err != nil {
		t.Fatal(err)
	}
	reader.bytes = 0

	load := grid.CachedOpacityLoader(2*mooOpacityRecordSize + mooOpacityRecordSize - 1)
	for _, index := range []int{0, 1, 0, 2, 0, 1} {
		got, err := load(index)
		if err != nil {
			t.Fatal(err)
		}
		if index == 0 {
			if !reflect.DeepEqual(got, want) {
				t.Fatal("cached opacity differs from the direct read")
			}
			got.Absorption[0] = -1
		}
	}
	if reader.bytes != 4*mooOpacityRecordSize {
		t.Fatalf("read %d bytes, want four opacity records", reader.bytes)
	}

	reader.bytes = 0
	load = grid.CachedOpacityLoader(mooOpacityRecordSize - 1)
	for range 2 {
		if _, err := load(0); err != nil {
			t.Fatal(err)
		}
	}
	if reader.bytes != 2*mooOpacityRecordSize {
		t.Fatalf("read %d bytes, want two opacity records with a sub-record budget", reader.bytes)
	}
}

func TestCachedMOOOpacitySharesReadsAndRetriesErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := makeOpacityTestGrid(t)
		source := bytes.NewReader(data)
		started, release := make(chan struct{}), make(chan struct{})
		readErr := errors.New("temporary source failure")
		var reads atomic.Int32
		reader := opacityReadAtFunc(func(p []byte, offset int64) (int, error) {
			if offset == modRecordSize && reads.Add(1) == 1 {
				close(started)
				<-release
				return 0, readErr
			}
			return source.ReadAt(p, offset)
		})
		grid, err := ReadMOOGrid(reader, int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		load := grid.CachedOpacityLoader(2 * mooOpacityRecordSize)
		results := make(chan error, 2)
		read := func() {
			_, err := load(0)
			results <- err
		}
		go read()
		<-started
		go read()
		synctest.Wait()
		if _, err := load(1); err != nil {
			t.Errorf("unrelated record failed: %v", err)
		}
		close(release)
		for range 2 {
			if err := <-results; !errors.Is(err, readErr) {
				t.Errorf("shared read returned %v, want %v", err, readErr)
			}
		}
		for range 2 {
			if _, err := load(0); err != nil {
				t.Fatal(err)
			}
		}
		if got := reads.Load(); got != 2 {
			t.Fatalf("got %d physical reads, want one shared read and one retry", got)
		}
	})
}

type opacityReadAtFunc func([]byte, int64) (int, error)

func (read opacityReadAtFunc) ReadAt(p []byte, offset int64) (int, error) {
	return read(p, offset)
}
