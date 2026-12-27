// SPDX-License-Identifier: GPL-3.0-or-later

// Run a bundled PFANT stellar setup with the GoFANT SDK.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/mssr87/gofant"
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

	inputs, options, err := gofant.ReadPFANTRun(gofant.PFANTRunFiles{
		Open: remote.open, Grid: grid.Grid(), LoadOpacity: grid.ReadOpacity,
	})
	if err != nil {
		log.Fatal(err)
	}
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

	result := must(inputs.Run(ctx, options))

	processed := result.Broadened
	waves := processed.WavelengthsAngstrom
	if result.Selection.Outside {
		fmt.Printf("%s: using the MARCS grid endpoint for an out-of-range coordinate\n", dataset)
	}
	fmt.Printf("%s: %d samples from %.2f to %.2f Å, minimum normalized flux %.4f\n",
		dataset, len(waves), waves[0], waves[len(waves)-1], slices.Min(processed.Normalized))
}

func must[T any](value T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return value
}
