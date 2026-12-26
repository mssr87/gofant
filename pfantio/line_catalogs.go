// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"fmt"
	"io"
	"sync"

	"github.com/mssr87/gofant/atomic"
	"github.com/mssr87/gofant/molecular"
)

// LineCatalogs contains the parsed PFANT atomic and molecular transitions.
// Callers can share the slices read-only across synthesis runs.
type LineCatalogs struct {
	Atomic    []atomic.Transition
	Molecular []molecular.Species
}

// ReadLineCatalogs reads two independent PFANT catalog streams. Zero or one
// worker reads them serially. A higher limit allows the two reads to overlap;
// there is only one parser per stream. The caller owns both readers.
func ReadLineCatalogs(atoms, molecules io.Reader, workers int) (LineCatalogs, error) {
	if workers < 0 || atoms == nil || molecules == nil {
		return LineCatalogs{}, fmt.Errorf("line catalog loading requires two readers and a nonnegative worker limit")
	}
	if workers <= 1 {
		atomicLines, err := ReadAtomicTransitions(atoms)
		if err != nil {
			return LineCatalogs{}, err
		}
		molecularLines, err := ReadMolecularCatalog(molecules)
		if err != nil {
			return LineCatalogs{}, err
		}
		return LineCatalogs{Atomic: atomicLines, Molecular: molecularLines}, nil
	}

	var group sync.WaitGroup
	var atomicLines []atomic.Transition
	var atomicErr error
	group.Go(func() { atomicLines, atomicErr = ReadAtomicTransitions(atoms) })
	molecularLines, molecularErr := ReadMolecularCatalog(molecules)
	group.Wait()
	if atomicErr != nil {
		return LineCatalogs{}, atomicErr
	}
	if molecularErr != nil {
		return LineCatalogs{}, molecularErr
	}
	return LineCatalogs{Atomic: atomicLines, Molecular: molecularLines}, nil
}
