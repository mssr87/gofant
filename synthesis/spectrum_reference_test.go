// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
)

func TestSolarHydrogenSpectrumReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_BASELINE")
	if root == "" {
		t.Skip("set GOFANT_PFANT_BASELINE to the pinned PFANT reference output")
	}
	input := os.Getenv("GOFANT_PFANT_GO_INPUT")
	if input == "" {
		input = root
	}
	models, err := pfantio.ReadModelGrid(openReferenceAt(t, input, "modeles.mod"))
	if err != nil || len(models) != 1 {
		t.Fatalf("read reference model: got %d models, %v", len(models), err)
	}
	model, opacity, err := pfantio.ReadOpacity(openReferenceAt(t, input, "modeles.opa"), models[0])
	if err != nil {
		t.Fatal(err)
	}
	ionization, err := pfantio.ReadIonizationTable(openReferenceAt(t, root, "absoru2.dat"))
	if err != nil {
		t.Fatal(err)
	}

	wavelengths, depths, err := pfantio.ReadHydrogenProfile(openReferenceAt(t, input, "Halpha"), len(model.Layers))
	if err != nil {
		t.Fatal(err)
	}

	profile := hydrogen.OpticalDepthProfile{WavelengthsAngstrom: wavelengths, Layers: len(model.Layers), Depth: depths}
	trace := bufio.NewReader(openReferenceAt(t, root, "continuum.trace"))
	lineTrace := bufio.NewReader(openReferenceAt(t, root, "hydrogen.trace"))
	scan := func(reader *bufio.Reader, dst ...any) {
		t.Helper()
		if _, err := fmt.Fscan(reader, dst...); err != nil {
			t.Fatal(err)
		}
	}
	var layers, samples int
	var start, guard, massFactor float64
	scan(trace, &layers, &samples, &start, &guard, &massFactor)
	if layers != len(model.Layers) || samples != 1002 || start != 6550 || guard != 6570+.02 {
		t.Fatalf("unexpected reference interval: %d layers, %d samples, [%g, %g]", layers, samples, start, guard)
	}

	var lineLayers, lineSamples int
	scan(lineTrace, &lineLayers, &lineSamples)
	if lineLayers != layers || lineSamples != samples {
		t.Fatalf("unexpected hydrogen trace dimensions: %d layers, %d samples", lineLayers, lineSamples)
	}

	active, seen := 0, 0
	maxRelative := make(map[string]float64)
	compare := func(name string, layer int, got, want float64) {
		t.Helper()
		relative := math.Abs(got-want) / math.Max(math.Abs(want), 1e-300)
		if math.IsNaN(relative) || relative > 5e-12 {
			t.Fatalf("%s at sample %d layer %d: got %.17g, want %.17g (relative error %.3g)", name, seen, layer, got, want, relative)
		}
		maxRelative[name] = max(maxRelative[name], relative)
	}
	spectrum, err := calculateSpectrum(model, opacity, ionization, Interval{6550, 6570, .02},
		SpectrumOptions{Flux: FluxOptions{UseDiskPosition: true, Mu: 1}, Hydrogen: &profile},
		func(sample spectrumSample) error {
			var want float64
			scan(trace, &want)
			if sample.wavelength != want {
				t.Fatalf("sample %d wavelength: got %.17g, want %.17g", seen, sample.wavelength, want)
			}
			compare("mass factor", 0, sample.massFactor, massFactor)
			for _, group := range []struct {
				name string
				got  []float64
			}{
				{"calculated opacity", sample.calculated},
				{"MARCS scattering", sample.scattering},
				{"total opacity", sample.opacity},
				{"Planck source", sample.source},
			} {
				for layer, value := range group.got {
					scan(trace, &want)
					compare(group.name, layer, value, want)
				}
			}
			scan(trace, &want)
			compare("raw continuum flux", 0, sample.continuum, want)
			var lineActive int
			scan(lineTrace, &lineActive, &want)
			if sample.wavelength != want || sample.useHydrogen != (lineActive == 1) {
				t.Fatalf("hydrogen trace sample %d: wavelength %g vs %g, active %t vs %d", seen, sample.wavelength, want, sample.useHydrogen, lineActive)
			}
			active += lineActive
			for layer, value := range sample.hydrogenDepth {
				scan(lineTrace, &want)
				compare("hydrogen depth", layer, value, want)
			}
			scan(lineTrace, &want)
			compare("raw line flux", 0, sample.flux, want)
			scan(lineTrace, &want)
			compare("raw normalized flux", 0, sample.normalized, want)
			seen++
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if seen != samples || len(spectrum.Flux) != 1001 || spectrum.WavelengthsAngstrom[1000] != 6570 {
		t.Fatalf("unexpected dimensions: %d trace samples, %d output samples", seen, len(spectrum.Flux))
	}
	if active == 0 {
		t.Fatal("the reference did not activate hydrogen absorption")
	}
	checkPrintedSpectrum(t, root, spectrum)
	t.Logf("compared %d raw samples (%d with hydrogen) and 1001 printed samples per spectrum; maximum relative errors %v", seen, active, maxRelative)
}

func openReferenceAt(t *testing.T, directory, name string) *os.File {
	t.Helper()
	file, err := os.Open(filepath.Join(directory, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func checkPrintedSpectrum(t *testing.T, root string, spectrum Spectrum) {
	t.Helper()
	for _, output := range []struct {
		name   string
		values []float64
		scale  float64
	}{
		{"flux.cont", spectrum.Continuum, 1e5},
		{"flux.spec", spectrum.Flux, 1e5},
		{"flux.norm", spectrum.Normalized, 1},
	} {
		printed := bufio.NewScanner(openReferenceAt(t, root, output.name))
		if !printed.Scan() || !printed.Scan() {
			t.Fatalf("missing %s data: %v", output.name, printed.Err())
		}
		want := strings.Fields(printed.Text())
		if len(want) != len(output.values) || printed.Scan() || printed.Err() != nil {
			t.Fatalf("unexpected %s dimensions: %d samples, %v", output.name, len(want), printed.Err())
		}
		for i, flux := range output.values {
			if got := fmt.Sprintf("%.5f", flux*output.scale); got != want[i] {
				t.Fatalf("%s sample %d: got %s, want %s", output.name, i, got, want[i])
			}
		}
	}
}
