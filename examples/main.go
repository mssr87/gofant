// SPDX-License-Identifier: GPL-3.0-or-later

// Run a bundled PFANT stellar setup with the GoFANT SDK.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
)

func main() {
	log.SetFlags(0)
	datasets := []string{
		"arcturus", "mu-leo", "sun-asplund-2009", "sun-asplund-2009-c-grevesse-o-stephen",
		"sun-grevesse-1996", "sun-grevesse-2015",
	}
	if len(os.Args) == 2 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		fmt.Printf("Usage: go run ./examples DATASET\nDatasets: %s\n", strings.Join(datasets, ", "))
		return
	}
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./examples DATASET (use --help to list datasets)")
	}
	dataset := os.Args[1]
	if !slices.Contains(datasets, dataset) {
		log.Fatalf("unknown dataset %q (use --help to list datasets)", dataset)
	}

	ctx := context.Background()
	client := &http.Client{Timeout: 2 * time.Minute}
	remote := must(resolve(ctx, client, dataset))
	grid := must(remote.openGrid())

	options := read(remote, "main.dat", gofant.ReadPFANTRunOptions)
	switch dataset {
	case "arcturus":
		// Widen the stock wavelength span to include H-alpha.
		options.Span.StartAngstrom = 6400
		options.Span.EndAngstrom = 6650
		options.Broadening = &gofant.Broadening{FWHMAngstrom: .3}
	case "mu-leo":
		// Use the nearest metallicity endpoint, as with PFANT --allow T.
		options.Atmosphere.AllowOutside = true
	}
	options.Workers = 4
	if options.Broadening == nil {
		options.Broadening = &gofant.Broadening{}
	}
	options.Broadening.StepAngstrom = 2 * options.Span.StepAngstrom

	hmap := read(remote, "hmap.dat", pfantio.ReadHydrogenMap)
	lines := make([]hydrogen.Transition, 0, len(hmap))
	for _, row := range hmap {
		lines = append(lines, hydrogen.Transition{
			LowerLevel: row.LowerLevel, UpperLevel: row.UpperLevel,
			CenterAngstrom: row.CenterAngstrom, ExcitationEV: row.ExcitationEV, C1: row.C1,
		})
	}
	inputs := gofant.Inputs{
		Grid: grid.Grid(), LoadOpacity: grid.ReadOpacity,
		Ionization:       read(remote, "absoru2.dat", pfantio.ReadIonizationTable),
		HydrogenLines:    lines,
		AtomicLines:      read(remote, "atoms.dat", pfantio.ReadAtomicTransitions),
		AtomicPartitions: read(remote, "partit.dat", pfantio.ReadAtomicPartitions),
		MolecularSpecies: read(remote, "molecules.dat", pfantio.ReadMolecularCatalog),
	}
	options.Composition.AbundancesPerHydrogen = read(remote, "abonds.dat", func(r io.Reader) (map[string]float64, error) {
		return pfantio.ReadAtomicAbundances(r, 0)
	})
	dissociation := read(remote, "dissoc.dat", pfantio.ReadDissociationTable)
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

func read[T any](remote remoteInputs, name string, parse func(io.Reader) (T, error)) T {
	source := must(remote.open(name))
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
