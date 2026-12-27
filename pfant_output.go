// SPDX-License-Identifier: GPL-3.0-or-later

package gofant

import (
	"context"
	"fmt"

	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/synthesis"
)

// PFANTSpectrumOutput supplies the destinations and plot scales for the
// legacy PFANT flux files. A nil destination omits that column.
type PFANTSpectrumOutput struct {
	Writers    pfantio.SpectrumFileWriters
	PlotScaleX float64
	PlotScaleY float64
}

// WritePFANTSpectrumFiles streams the raw synthesis intervals in wavelength
// order to PFANT-compatible writers, preserving shared interval endpoints.
// RunOptions.Broadening supplies only the FWHM header field. The caller owns
// the writers. An error or cancellation can leave partial output.
func (inputs Inputs) WritePFANTSpectrumFiles(ctx context.Context, options RunOptions, output PFANTSpectrumOutput) error {
	prepared, err := inputs.prepareRun(ctx, options)
	if err != nil {
		return err
	}
	header := pfantio.SpectrumFileHeader{
		Title: prepared.model.Title, TemperatureK: options.Target.TemperatureK, LogGravityCGS: options.Target.LogGravityCGS,
		AbundanceOffsetDex: options.Composition.AbundanceOffsetDex, HeliumAbundance: prepared.model.HeliumAbundance,
		StartAngstrom: options.Span.StartAngstrom, EndAngstrom: options.Span.EndAngstrom, StepAngstrom: options.Span.StepAngstrom,
		PlotScaleX: output.PlotScaleX, PlotScaleY: output.PlotScaleY,
	}
	if options.Broadening != nil {
		header.FWHMAngstrom = options.Broadening.FWHMAngstrom
	}

	var writer *pfantio.SpectrumFileWriter
	err = synthesis.StreamSpectrumBlocks(ctx, prepared.model, prepared.opacity, inputs.Ionization,
		options.Span, options.IntervalWidthAngstrom, prepared.synthesis, synthesis.BlockOptions{Workers: options.Workers},
		func(index, count int, block synthesis.Spectrum) error {
			if index == 0 {
				var err error
				writer, err = pfantio.NewSpectrumFileWriter(output.Writers, header, count)
				if err != nil {
					return err
				}
			}
			return writer.WriteBlock(pfantio.SpectrumBlock(block))
		})
	if err != nil {
		return fmt.Errorf("stream PFANT spectrum files: %w", err)
	}
	return writer.Finish()
}
