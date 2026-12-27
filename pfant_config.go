// SPDX-License-Identifier: GPL-3.0-or-later

package gofant

import (
	"io"

	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/synthesis"
)

// ReadPFANTRunOptions maps PFANT's main.dat to pipeline options. Supply
// the datasets and composition tables separately. The file's FWHM enables
// broadening when positive. Output spacing and worker limits are caller options.
func ReadPFANTRunOptions(r io.Reader) (RunOptions, error) {
	config, err := pfantio.ReadMainConfig(r)
	if err != nil {
		return RunOptions{}, err
	}
	options := RunOptions{
		Target: config.Parameters,
		Span: synthesis.Interval{
			StartAngstrom: config.LowerAngstrom, EndAngstrom: config.UpperAngstrom, StepAngstrom: config.StepAngstrom,
		},
		IntervalWidthAngstrom:  config.IntervalWidthAngstrom,
		Composition:            Composition{AbundanceOffsetDex: config.AbundanceOffsetDex},
		Flux:                   synthesis.FluxOptions{UseDiskPosition: config.UseDiskPosition, Mu: config.Mu},
		MicroturbulenceKMS:     config.MicroturbulenceKMS,
		MicroturbulenceLogTau:  config.MicroturbulenceLogTau,
		HydrogenMetallicityDex: &config.Parameters.FeH,
		PFANTOutput: PFANTOutputMetadata{
			FluxPrefix: config.FluxPrefix, PlotScaleX: config.PlotScaleX, PlotScaleY: config.PlotScaleY,
		},
	}
	if config.FWHMAngstrom > 0 {
		options.Broadening = &Broadening{FWHMAngstrom: config.FWHMAngstrom}
	}
	return options, nil
}
