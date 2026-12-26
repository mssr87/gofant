// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
)

func TestSolarBalmerRangeSpectrumReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_BASELINE")
	if root == "" {
		t.Skip("run reference/pfant/check-handoff.sh for the Balmer range reference")
	}
	model, opacity, ionization, options := loadSolarSpectrumInputs(t, root)
	options.Atomic, options.Molecular, options.Hydrogen = nil, nil, nil
	dir := filepath.Join(root, "balmer-range")
	config, err := pfantio.ReadHydrogenConfig(openReferenceAt(t, dir, "main.dat"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := pfantio.ReadHydrogenMap(openReferenceAt(t, dir, "hmap.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Filename != "Hdelta" || entries[1].Filename != "Hgamma" {
		t.Fatalf("unexpected Balmer profiles: %+v", entries)
	}
	for _, entry := range entries {
		waves, depths, err := pfantio.ReadHydrogenProfile(openReferenceAt(t, dir, entry.Filename), len(model.Layers))
		if err != nil {
			t.Fatal(err)
		}
		options.HydrogenProfiles = append(options.HydrogenProfiles, hydrogen.OpticalDepthProfile{
			WavelengthsAngstrom: waves, Layers: len(model.Layers), Depth: depths,
		})
	}

	span := Interval{StartAngstrom: config.LowerAngstrom, EndAngstrom: config.UpperAngstrom, StepAngstrom: .1}
	blocks, err := CalculateSpectrumBlocks(model, opacity, ionization, span, 80, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 4 {
		t.Fatalf("expected four Balmer intervals, got %d", len(blocks))
	}
	normAt := func(wavelength float64) float64 {
		for _, block := range blocks {
			for i, wave := range block.WavelengthsAngstrom {
				if math.Abs(wave-wavelength) < 1e-9 {
					return block.Normalized[i]
				}
			}
		}
		t.Fatalf("missing wavelength %g", wavelength)
		return 0
	}
	if delta, gamma, middle := normAt(4101.7), normAt(4340.5), normAt(4200); delta >= .95 || gamma >= .95 || middle != 1 {
		t.Fatalf("unexpected H-delta, H-gamma, and intervening continuum: %g, %g, %g", delta, gamma, middle)
	}

	header := pfantio.SpectrumFileHeader{
		Title: model.Title, TemperatureK: config.Parameters.TemperatureK,
		LogGravityCGS: config.Parameters.LogGravityCGS, AbundanceOffsetDex: config.Parameters.FeH, HeliumAbundance: model.HeliumAbundance,
		StartAngstrom: span.StartAngstrom, EndAngstrom: span.EndAngstrom, StepAngstrom: span.StepAngstrom,
		PlotScaleX: 1, PlotScaleY: 1, FWHMAngstrom: .1,
	}
	samples, maxRelative := checkRawSpectrumReference(t, dir, blocks)
	checkLegacySpectrumReference(t, dir, blocks, header, os.Getenv("GOFANT_PFANT_GO_SPECTRA"))
	t.Logf("%d blocks, %d printed samples per file, max relative flux difference %.3g", len(blocks), samples, maxRelative)
}

func checkRawSpectrumReference(t *testing.T, dir string, blocks []Spectrum) (int, float64) {
	t.Helper()
	trace := bufio.NewReader(openReferenceAt(t, dir, "blocks.trace"))
	scan := func(dst ...any) {
		t.Helper()
		if _, err := fmt.Fscan(trace, dst...); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	scan(&count)
	if count != len(blocks) {
		t.Fatalf("reference has %d blocks, Go has %d", count, len(blocks))
	}
	var maxRelative float64
	var samples int
	for i, block := range blocks {
		var rawCount int
		var start, end float64
		scan(&rawCount, &start, &end)
		expectedCount := len(block.Flux)
		if i == len(blocks)-1 {
			expectedCount++ // final guard sample
		}
		if start != block.WavelengthsAngstrom[0] || rawCount != expectedCount {
			t.Fatalf("reference block %d has unexpected range [%g, %g] and %d samples", i+1, start, end, rawCount)
		}
		for j := range rawCount {
			var wave, continuum, flux, normalized float64
			scan(&wave, &continuum, &flux, &normalized)
			if j == len(block.Flux) {
				continue // final guard sample
			}
			for column, pair := range [][2]float64{
				{block.WavelengthsAngstrom[j], wave}, {block.Continuum[j], continuum},
				{block.Flux[j], flux}, {block.Normalized[j], normalized},
			} {
				relative := math.Abs(pair[0]-pair[1]) / math.Abs(pair[1])
				if math.IsNaN(relative) || relative > 5e-12 {
					t.Fatalf("block %d sample %d column %d: got %.17g, want %.17g (relative error %.3g)",
						i+1, j, column, pair[0], pair[1], relative)
				}
				if column != 0 {
					maxRelative = max(maxRelative, relative)
				}
			}
			samples++
		}
	}

	return samples, maxRelative
}

func checkLegacySpectrumReference(t *testing.T, dir string, blocks []Spectrum, header pfantio.SpectrumFileHeader, target string) {
	t.Helper()
	fileBlocks := make([]pfantio.SpectrumBlock, len(blocks))
	for i, block := range blocks {
		fileBlocks[i] = pfantio.SpectrumBlock(block)
	}
	var spec, cont, norm bytes.Buffer
	writers := pfantio.SpectrumFileWriters{Line: &spec, Continuum: &cont, Normalized: &norm}
	if err := pfantio.WriteSpectrumFiles(writers, header, fileBlocks); err != nil {
		t.Fatal(err)
	}
	for _, output := range []struct {
		name string
		data []byte
	}{{"flux.spec", spec.Bytes()}, {"flux.cont", cont.Bytes()}, {"flux.norm", norm.Bytes()}} {
		want, err := os.ReadFile(filepath.Join(dir, output.name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(output.data, want) {
			for i := range min(len(output.data), len(want)) {
				if output.data[i] != want[i] {
					t.Fatalf("%s differs at byte %d: Go %q, PFANT %q", output.name, i, output.data[i], want[i])
				}
			}
			t.Fatalf("%s size differs: Go %d, PFANT %d", output.name, len(output.data), len(want))
		}
		if target != "" {
			if err := os.WriteFile(filepath.Join(target, output.name), output.data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("%s matches byte for byte", output.name)
	}
}
