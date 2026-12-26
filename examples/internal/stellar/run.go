// SPDX-License-Identifier: GPL-3.0-or-later

// Package stellar shares dataset loading between the runnable examples.
package stellar

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/synthesis"
)

// Solar runs one of PFANT's solar compositions with the shared solar settings.
func Solar(dataset string) {
	Run(dataset, gofant.RunOptions{
		Target:                atmosphere.Parameters{TemperatureK: 5777, LogGravityCGS: 4.44},
		Span:                  synthesis.Interval{StartAngstrom: 6530, EndAngstrom: 6590, StepAngstrom: .02},
		IntervalWidthAngstrom: 10,
		MicroturbulenceKMS:    []float64{1},
		Broadening:            &gofant.Broadening{StepAngstrom: .04, FWHMAngstrom: .12},
		Workers:               4,
	})
}

// Run loads the pinned stellar setup remotely or from a local directory.
func Run(dataset string, options gofant.RunOptions) {
	log.SetFlags(0)
	ctx := context.Background()
	client := &http.Client{Timeout: 2 * time.Minute}
	var grid *pfantio.MOOGrid
	var open func(string) (io.ReadCloser, error)
	switch len(os.Args) {
	case 1:
		remote := must(resolve(ctx, client, dataset))
		grid = must(remote.openGrid())
		open = remote.open
	case 2:
		dir := os.Args[1]
		source := must(os.Open(filepath.Join(dir, "grid.moo")))
		defer source.Close()
		grid = must(pfantio.ReadMOOGrid(source, must(source.Stat()).Size()))
		open = func(name string) (io.ReadCloser, error) {
			return os.Open(filepath.Join(dir, name))
		}
	default:
		log.Fatal("expected at most one argument, the local dataset directory")
	}

	hmap := read(open, "hmap.dat", pfantio.ReadHydrogenMap)
	lines := make([]hydrogen.Transition, 0, len(hmap))
	for _, row := range hmap {
		lines = append(lines, hydrogen.Transition{
			LowerLevel: row.LowerLevel, UpperLevel: row.UpperLevel,
			CenterAngstrom: row.CenterAngstrom, ExcitationEV: row.ExcitationEV, C1: row.C1,
		})
	}
	inputs := gofant.Inputs{
		Grid: grid.Grid(), LoadOpacity: grid.ReadOpacity,
		Ionization:       read(open, "absoru2.dat", pfantio.ReadIonizationTable),
		HydrogenLines:    lines,
		AtomicLines:      read(open, "atoms.dat", pfantio.ReadAtomicTransitions),
		AtomicPartitions: read(open, "partit.dat", pfantio.ReadAtomicPartitions),
		MolecularSpecies: read(open, "molecules.dat", pfantio.ReadMolecularCatalog),
	}
	options.Composition.AbundancesPerHydrogen = read(open, "abonds.dat", func(r io.Reader) (map[string]float64, error) {
		return pfantio.ReadAtomicAbundances(r, 0)
	})
	dissociation := read(open, "dissoc.dat", pfantio.ReadDissociationTable)
	options.Composition.Dissociation = &dissociation
	result := must(inputs.Run(ctx, options))

	processed := result.Broadened
	waves := processed.WavelengthsAngstrom
	if result.Selection.Outside {
		fmt.Printf("%s: using the MARCS grid endpoint for an out-of-range coordinate\n", dataset)
	}
	fmt.Printf("%s: %d samples from %.2f to %.2f Å, minimum normalized flux %.4f\n",
		dataset, len(waves), waves[0], waves[len(waves)-1], slices.Min(processed.Normalized))
}

func read[T any](open func(string) (io.ReadCloser, error), name string, parse func(io.Reader) (T, error)) T {
	source := must(open(name))
	defer source.Close()
	result, err := parse(source)
	if err != nil {
		log.Fatalf("%s: %v", name, err)
	}
	return result
}

func must[T any](value T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return value
}
