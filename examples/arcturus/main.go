// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/examples/internal/stellar"
	"github.com/mssr87/gofant/synthesis"
)

func main() {
	stellar.Run("arcturus", gofant.RunOptions{
		Target:                atmosphere.Parameters{TemperatureK: 4275, LogGravityCGS: 1.55, FeH: -.54},
		Span:                  synthesis.Interval{StartAngstrom: 6400, EndAngstrom: 6650, StepAngstrom: .02},
		IntervalWidthAngstrom: 10,
		Composition:           gofant.Composition{AbundanceOffsetDex: -.54},
		MicroturbulenceKMS:    []float64{1.65},
		Broadening:            &gofant.Broadening{StepAngstrom: .04, FWHMAngstrom: .3},
		Workers:               4,
	})
}
