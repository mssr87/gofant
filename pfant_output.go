// SPDX-License-Identifier: GPL-3.0-or-later

package gofant

import (
	"context"
	"fmt"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/synthesis"
)

// PFANTOutputMetadata holds the main.dat filename prefix and plot scales.
// The caller chooses the actual destinations.
type PFANTOutputMetadata struct {
	FluxPrefix             string
	PlotScaleX, PlotScaleY float64
}

// PFANTSpectrumOutput supplies the destinations and plot scales for the
// legacy PFANT flux files. A nil destination omits that column. If both
// scales are zero, the writer uses RunOptions.PFANTOutput's scales.
type PFANTSpectrumOutput struct {
	Writers    pfantio.SpectrumFileWriters
	PlotScaleX float64
	PlotScaleY float64
}

// SpectrumBlock contains one raw synthesis interval. Index is zero-based,
// Count is the total number of blocks, and Spectrum owns its slices. Header
// contains the run metadata for writing PFANT spectrum files.
type SpectrumBlock struct {
	Index, Count int
	Spectrum     synthesis.Spectrum
	Header       pfantio.SpectrumFileHeader
}

// StreamSpectrumBlocks prepares the run once and delivers raw spectrum blocks
// in wavelength order, preserving shared interval endpoints. The callback
// can retain or write each block. Returning an error stops delivery.
// RunOptions.Broadening supplies the header FWHM. For whole-spectrum
// broadening, use Run or process the collected samples after streaming.
func (inputs Inputs) StreamSpectrumBlocks(ctx context.Context, options RunOptions, emit func(SpectrumBlock) error) (atmosphere.Selection, error) {
	if emit == nil {
		return atmosphere.Selection{}, fmt.Errorf("synthesis streaming requires a block callback")
	}
	prepared, err := inputs.prepareRun(ctx, options)
	if err != nil {
		return atmosphere.Selection{}, err
	}
	target := options.Target
	if options.Prepared != nil && target == (atmosphere.Parameters{}) {
		target = prepared.model.Parameters
	}
	header := pfantio.SpectrumFileHeader{
		Title: prepared.model.Title, TemperatureK: target.TemperatureK, LogGravityCGS: target.LogGravityCGS,
		AbundanceOffsetDex: options.Composition.AbundanceOffsetDex, HeliumAbundance: prepared.model.HeliumAbundance,
		StartAngstrom: options.Span.StartAngstrom, EndAngstrom: options.Span.EndAngstrom, StepAngstrom: options.Span.StepAngstrom,
		PlotScaleX: options.PFANTOutput.PlotScaleX, PlotScaleY: options.PFANTOutput.PlotScaleY,
	}
	if options.Broadening != nil {
		header.FWHMAngstrom = options.Broadening.FWHMAngstrom
	}

	err = synthesis.StreamSpectrumBlocks(ctx, prepared.model, prepared.opacity, inputs.Ionization,
		options.Span, options.IntervalWidthAngstrom, prepared.synthesis,
		synthesis.BlockOptions{Workers: options.Workers, Progress: options.Progress},
		func(index, count int, block synthesis.Spectrum) error {
			return emit(SpectrumBlock{Index: index, Count: count, Spectrum: block, Header: header})
		})
	return prepared.selection, err
}

// WritePFANTSpectrumFiles streams the raw synthesis intervals in wavelength
// order to PFANT-compatible writers, preserving shared interval endpoints.
// RunOptions.Broadening supplies only the FWHM header field. The caller owns
// the writers. An error or cancellation can leave partial output.
func (inputs Inputs) WritePFANTSpectrumFiles(ctx context.Context, options RunOptions, output PFANTSpectrumOutput) error {
	if output.PlotScaleX != 0 || output.PlotScaleY != 0 {
		options.PFANTOutput.PlotScaleX, options.PFANTOutput.PlotScaleY = output.PlotScaleX, output.PlotScaleY
	}
	var writer *pfantio.SpectrumFileWriter
	_, err := inputs.StreamSpectrumBlocks(ctx, options, func(block SpectrumBlock) error {
		if block.Index == 0 {
			var err error
			writer, err = pfantio.NewSpectrumFileWriter(output.Writers, block.Header, block.Count)
			if err != nil {
				return err
			}
		}
		return writer.WriteBlock(pfantio.SpectrumBlock(block.Spectrum))
	})
	if err != nil {
		return fmt.Errorf("stream PFANT spectrum files: %w", err)
	}
	return writer.Finish()
}
