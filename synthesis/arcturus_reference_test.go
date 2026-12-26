// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/pfantio"
)

func TestArcturusSpectrumReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_ARCTURUS")
	if root == "" {
		t.Skip("run reference/pfant/check-arcturus.sh for the Arcturus reference")
	}
	input := os.Getenv("GOFANT_PFANT_GO_INPUT")
	if input == "" {
		input = root
	}
	model, opacity, ionization, options := loadSpectrumReferenceInputs(t, root, input)
	config, err := pfantio.ReadHydrogenConfig(openReferenceAt(t, root, "main.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if config.UseDiskPosition || config.Parameters.TemperatureK != 4275 ||
		config.Parameters.LogGravityCGS != 1.55 || config.Parameters.FeH != -.54 ||
		config.LowerAngstrom != 6059 || config.UpperAngstrom != 6065 {
		t.Fatalf("unexpected pinned Arcturus configuration: %+v", config)
	}
	for _, tc := range []struct {
		name        string
		span        Interval
		width       float64
		withH       bool
		wantBlocks  int
		wantSamples int
	}{
		{"stock", Interval{6059, 6065, .02}, 10, false, 1, 301},
		{"halpha-window", Interval{6550, 6570, .02}, 8, true, 3, 1003},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := options
			if !tc.withH {
				opts.Hydrogen = nil
			}
			blocks, err := CalculateSpectrumBlocks(model, opacity, ionization, tc.span, tc.width, opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(blocks) != tc.wantBlocks {
				t.Fatalf("got %d blocks, want %d", len(blocks), tc.wantBlocks)
			}
			dir := filepath.Join(root, tc.name)
			samples, maxRelative := checkRawSpectrumReference(t, dir, blocks)
			if samples != tc.wantSamples {
				t.Fatalf("compared %d samples, want %d", samples, tc.wantSamples)
			}
			header := pfantio.SpectrumFileHeader{
				Title: model.Title, TemperatureK: config.Parameters.TemperatureK,
				LogGravityCGS: config.Parameters.LogGravityCGS, AbundanceOffsetDex: config.Parameters.FeH, HeliumAbundance: model.HeliumAbundance,
				StartAngstrom: tc.span.StartAngstrom, EndAngstrom: tc.span.EndAngstrom, StepAngstrom: tc.span.StepAngstrom,
				PlotScaleX: 5, PlotScaleY: 1, FWHMAngstrom: .12,
			}
			checkLegacySpectrumReference(t, dir, blocks, header, "")
			var spec, cont, norm bytes.Buffer
			writers := pfantio.SpectrumFileWriters{Line: &spec, Continuum: &cont, Normalized: &norm}
			var writer *pfantio.SpectrumFileWriter
			err = StreamSpectrumBlocks(t.Context(), model, opacity, ionization, tc.span, tc.width, opts, BlockOptions{Workers: 3},
				func(index, count int, block Spectrum) error {
					if index == 0 {
						var err error
						writer, err = pfantio.NewSpectrumFileWriter(writers, header, count)
						if err != nil {
							return err
						}
					}
					return writer.WriteBlock(pfantio.SpectrumBlock(block))
				})
			if err != nil {
				t.Fatal(err)
			}
			if err := writer.Finish(); err != nil {
				t.Fatal(err)
			}
			for name, got := range map[string]*bytes.Buffer{"flux.spec": &spec, "flux.cont": &cont, "flux.norm": &norm} {
				want, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got.Bytes(), want) {
					t.Errorf("streamed %s differs from pinned PFANT", name)
				}
			}

			t.Logf("%d blocks, %d printed samples per file, maximum relative flux difference %.3g", len(blocks), samples, maxRelative)
		})
	}
}
