// SPDX-License-Identifier: GPL-3.0-or-later

package gofant

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
)

// PFANTRunFiles describes a PFANT input set and an already opened grid.
// Open resolves PFANT filenames and transfers ownership of each reader to
// ReadPFANTRun. Wrap fs.ErrNotExist for missing files. The caller retains
// ownership of the grid and any resources used by LoadOpacity.
//
// By default all three line sources are loaded. Set SkipHydrogen,
// SkipAtomic, or SkipMolecular to omit a source and its catalog files.
type PFANTRunFiles struct {
	Open                                    func(name string) (io.ReadCloser, error)
	Grid                                    atmosphere.Grid
	LoadOpacity                             func(gridIndex int) (atmosphere.Opacity, error)
	SkipHydrogen, SkipAtomic, SkipMolecular bool
}

// ReadPFANTRun loads the standard PFANT inputs and main.dat using files.Open.
// It prefers mollist.dat over molecules.dat and uses PFANT's automatic
// dissociation table when dissoc.dat is absent. The returned inputs can be
// reused across targets. Supply the grid separately to choose how to open it,
// or set RunOptions.Prepared before running with an existing atmosphere.
func ReadPFANTRun(files PFANTRunFiles) (Inputs, RunOptions, error) {
	if files.Open == nil {
		return Inputs{}, RunOptions{}, fmt.Errorf("a PFANT input opener is required")
	}
	options, err := readPFANTFile(files.Open, "main.dat", ReadPFANTRunOptions)
	if err != nil {
		return Inputs{}, RunOptions{}, err
	}
	inputs := Inputs{Grid: files.Grid, LoadOpacity: files.LoadOpacity}
	inputs.Ionization, err = readPFANTFile(files.Open, "absoru2.dat", pfantio.ReadIonizationTable)
	if err != nil {
		return Inputs{}, RunOptions{}, err
	}
	if !files.SkipHydrogen {
		rows, err := readPFANTFile(files.Open, "hmap.dat", pfantio.ReadHydrogenMap)
		if err != nil {
			return Inputs{}, RunOptions{}, err
		}
		inputs.HydrogenLines = make([]hydrogen.Transition, len(rows))
		for i, row := range rows {
			inputs.HydrogenLines[i] = hydrogen.Transition{
				LowerLevel: row.LowerLevel, UpperLevel: row.UpperLevel,
				CenterAngstrom: row.CenterAngstrom, ExcitationEV: row.ExcitationEV, C1: row.C1,
			}
		}
	}
	if !files.SkipAtomic {
		inputs.AtomicLines, err = readPFANTFile(files.Open, "atoms.dat", pfantio.ReadAtomicTransitions)
		if err != nil {
			return Inputs{}, RunOptions{}, err
		}
		inputs.AtomicPartitions, err = readPFANTFile(files.Open, "partit.dat", pfantio.ReadAtomicPartitions)
		if err != nil {
			return Inputs{}, RunOptions{}, err
		}
	}
	if !files.SkipMolecular {
		list, err := openPFANTFile(files.Open, "mollist.dat", true)
		if err != nil {
			return Inputs{}, RunOptions{}, err
		}
		if list == nil {
			inputs.MolecularSpecies, err = readPFANTFile(files.Open, "molecules.dat", pfantio.ReadMolecularCatalog)
		} else {
			inputs.MolecularSpecies, err = pfantio.ReadMolecularCatalogList(list, func(name string) (io.ReadCloser, error) {
				return openPFANTFile(files.Open, name, false)
			})
			err = errors.Join(err, list.Close())
			if err != nil {
				err = fmt.Errorf("read mollist.dat: %w", err)
			}
		}
		if err != nil {
			return Inputs{}, RunOptions{}, err
		}
	}
	if !files.SkipAtomic || !files.SkipMolecular {
		abonds, err := openPFANTFile(files.Open, "abonds.dat", false)
		if err != nil {
			return Inputs{}, RunOptions{}, err
		}
		dissoc, err := openPFANTFile(files.Open, "dissoc.dat", true)
		if err != nil {
			return Inputs{}, RunOptions{}, errors.Join(err, abonds.Close())
		}
		abundances, table, err := pfantio.ReadAbundancesAndDissociation(abonds, dissoc)
		err = errors.Join(err, abonds.Close())
		if dissoc != nil {
			err = errors.Join(err, dissoc.Close())
		}
		if err != nil {
			return Inputs{}, RunOptions{}, fmt.Errorf("read PFANT abundances and dissociation: %w", err)
		}
		options.Composition.AbundancesPerHydrogen = abundances
		options.Composition.Dissociation = &table
	}
	return inputs, options, nil
}

func openPFANTFile(open func(string) (io.ReadCloser, error), name string, optional bool) (io.ReadCloser, error) {
	reader, err := open(name)
	if optional && errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open PFANT input %q: %w", name, err)
	}
	if reader == nil {
		return nil, fmt.Errorf("open PFANT input %q returned a nil reader", name)
	}
	return reader, nil
}

func readPFANTFile[T any](open func(string) (io.ReadCloser, error), name string, parse func(io.Reader) (T, error)) (T, error) {
	reader, err := openPFANTFile(open, name, false)
	if err != nil {
		var zero T
		return zero, err
	}
	value, err := parse(reader)
	if err := errors.Join(err, reader.Close()); err != nil {
		return value, fmt.Errorf("read PFANT input %q: %w", name, err)
	}
	return value, nil
}
