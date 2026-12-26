// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/examples/internal/stellar"
	"github.com/mssr87/gofant/synthesis"
)

func main() {
	stellar.Run("mu-leo", gofant.RunOptions{
		Target: atmosphere.Parameters{TemperatureK: 4540, LogGravityCGS: 2.2, FeH: .29},
		// The hosted grid ends below the stock target's metallicity. Allow
		// interpolation using its nearest endpoint, as with PFANT --allow T.
		Atmosphere:            atmosphere.Options{AllowOutside: true},
		Span:                  synthesis.Interval{StartAngstrom: 5650, EndAngstrom: 5700, StepAngstrom: .01},
		IntervalWidthAngstrom: 10,
		Composition:           gofant.Composition{AbundanceOffsetDex: .29},
		MicroturbulenceKMS:    []float64{1.2},
		Broadening:            &gofant.Broadening{StepAngstrom: .02, FWHMAngstrom: .12},
		Workers:               4,
	})
}
