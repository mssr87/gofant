// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/atomic"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
)

func TestSolarAtomicSpectrumReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_BASELINE")
	if root == "" {
		t.Skip("run reference/pfant/check-handoff.sh to build the atomic reference")
	}
	input := os.Getenv("GOFANT_PFANT_GO_INPUT")
	if input == "" {
		input = root
	}
	models, err := pfantio.ReadModelGrid(openReferenceAt(t, input, "modeles.mod"))
	if err != nil || len(models) != 1 {
		t.Fatalf("read reference atmosphere: got %d models, %v", len(models), err)
	}
	model, opacity, err := pfantio.ReadOpacity(openReferenceAt(t, input, "modeles.opa"), models[0])
	if err != nil {
		t.Fatal(err)
	}
	table, err := pfantio.ReadIonizationTable(openReferenceAt(t, root, "absoru2.dat"))
	if err != nil {
		t.Fatal(err)
	}
	partitions, err := pfantio.ReadAtomicPartitions(openReferenceAt(t, root, "partit.dat"))
	if err != nil {
		t.Fatal(err)
	}
	config, err := pfantio.ReadHydrogenConfig(openReferenceAt(t, root, "main.dat"))
	if err != nil {
		t.Fatal(err)
	}
	abundances, err := pfantio.ReadAtomicAbundances(openReferenceAt(t, root, "abonds.dat"), config.Parameters.FeH)
	if err != nil {
		t.Fatal(err)
	}
	dissociation, err := pfantio.ReadDissociationTable(openReferenceAt(t, root, "dissoc.dat"))
	if err != nil {
		t.Fatal(err)
	}
	pressures, err := equilibrium.DissociationPressures(model, dissociation, config.Parameters.FeH)
	if err != nil {
		t.Fatal(err)
	}
	options := SpectrumOptions{
		Flux: FluxOptions{UseDiskPosition: config.UseDiskPosition, Mu: config.Mu},
		Atomic: &AtomicOptions{
			Partitions: partitions, AbundancesPerHydrogen: abundances,
			MicroturbulenceKMS: config.MicroturbulenceKMS, Dissociation: &dissociation, AbundanceOffsetDex: config.Parameters.FeH,
		},
	}
	populations, err := equilibrium.SynthesisPopulations(model, table)
	if err != nil {
		t.Fatal(err)
	}
	wavelengths, depths, err := pfantio.ReadHydrogenProfile(openReferenceAt(t, input, "Halpha"), len(model.Layers))
	if err != nil {
		t.Fatal(err)
	}
	profile := hydrogen.OpticalDepthProfile{WavelengthsAngstrom: wavelengths, Layers: len(model.Layers), Depth: depths}

	type expectedLine struct {
		element string
		stage   int
		center  float64
	}
	iron := []expectedLine{{"FE", 1, 6556.787}}
	// Preserve atoms.dat order, which differs from wavelength order.
	blend := []expectedLine{
		{"FE", 1, 6556.787}, {"CR", 2, 6556.946}, {"TI", 1, 6549.896}, {"SI", 1, 6556.830},
	}
	halpha := Interval{StartAngstrom: 6550, EndAngstrom: 6570, StepAngstrom: .02}
	oxygen := Interval{StartAngstrom: 6453, EndAngstrom: 6455, StepAngstrom: .02}
	for _, tc := range []struct {
		name, catalog string
		want          []expectedLine
		profile       *hydrogen.OpticalDepthProfile
		interval      Interval
		printed       int
		required      string
	}{
		{"atomic-only", "atomic-line.dat", iron, nil, halpha, 1001, ""},
		{"atomic-hydrogen", "atomic-line.dat", iron, &profile, halpha, 1001, ""},
		{"atomic-blend", "atomic-blend.dat", blend, &profile, halpha, 1001, ""},
		{"atomic-full", "atoms.dat", nil, &profile, halpha, 1001, "C"},
		{"oxygen-full", "atoms.dat", nil, nil, oxygen, 101, "O"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines, err := pfantio.ReadAtomicTransitions(openReferenceAt(t, root, tc.catalog))
			wantCount := len(tc.want)
			if tc.want == nil {
				wantCount = 289602
			}
			if err != nil || len(lines) != wantCount {
				t.Fatalf("read atomic reference catalog: got %d lines, want %d, error %v", len(lines), wantCount, err)
			}
			guard := tc.interval.EndAngstrom + tc.interval.StepAngstrom
			var selected []atomic.Transition
			hasRequired := tc.required == ""
			for _, line := range lines {
				radius := line.WingRadius()
				if line.WavelengthAngstrom >= tc.interval.StartAngstrom-radius && line.WavelengthAngstrom <= guard+radius {
					selected = append(selected, line)
					hasRequired = hasRequired || line.Element == tc.required
				}
			}
			if !hasRequired {
				t.Fatalf("reference did not select any %s transitions", tc.required)
			}
			atomicOptions := *options.Atomic
			atomicOptions.Transitions = lines
			options := options
			options.Atomic, options.Hydrogen = &atomicOptions, tc.profile
			dir := filepath.Join(root, tc.name)
			trace := bufio.NewReader(openReferenceAt(t, dir, "atomic.trace"))
			scan := func(dst ...any) {
				t.Helper()
				if _, err := fmt.Fscan(trace, dst...); err != nil {
					t.Fatal(err)
				}
			}
			var layers, samples, count int
			scan(&layers, &samples, &count)
			if layers != len(model.Layers) || samples != tc.printed+1 || count != len(selected) {
				t.Fatalf("unexpected atomic trace dimensions: %d layers, %d samples, %d lines", layers, samples, count)
			}

			seen, active := 0, 0
			maxRelative := make(map[string]float64)
			compare := func(name string, layer int, got, want float64) {
				t.Helper()
				relative := math.Abs(got-want) / math.Max(math.Abs(want), 1e-300)
				if math.IsNaN(relative) || relative > 5e-12 {
					t.Fatalf("%s at sample %d layer %d: got %.17g, want %.17g (relative error %.3g)", name, seen, layer, got, want, relative)
				}
				maxRelative[name] = max(maxRelative[name], relative)
			}
			for i, pressure := range pressures {
				var hydrogen, carbon, oxygen float64
				scan(&hydrogen, &carbon, &oxygen)
				compare("neutral hydrogen pressure", i, pressure.Hydrogen, hydrogen)
				compare("neutral carbon pressure", i, pressure.Carbon, carbon)
				compare("neutral oxygen pressure", i, pressure.Oxygen, oxygen)
			}
			for i, line := range selected {
				if tc.want != nil && (expectedLine{line.Element, line.IonizationStage, line.WavelengthAngstrom}) != tc.want[i] {
					t.Fatalf("unexpected reference line %d: %+v", i, line)
				}
				var wavelength, radius float64
				scan(&wavelength, &radius)
				if wavelength != line.WavelengthAngstrom || radius != line.WingRadius() {
					t.Fatalf("unexpected trace for line %d: wavelength %g and radius %g", i, wavelength, radius)
				}
				prepared, err := atomic.PrepareLineWithDissociation(model, populations, line, partitions[line.Element], abundances[line.Element], options.Atomic.MicroturbulenceKMS, pressures)
				if err != nil {
					t.Fatal(err)
				}
				for j, layer := range prepared.Layers {
					var population, width, damping float64
					scan(&population, &width, &damping)
					compare("population", j, layer.Population, population)
					compare("Doppler width", j, layer.WidthCM, width)
					compare("damping", j, layer.Damping, damping)
				}
			}
			spectrum, err := calculateSpectrum(model, opacity, table, tc.interval, options, func(sample spectrumSample) error {
				var wave, want float64
				scan(&wave)
				if sample.wavelength != wave {
					t.Fatalf("sample %d wavelength: got %.17g, want %.17g", seen, sample.wavelength, wave)
				}
				for i, value := range sample.atomicOpacity {
					scan(&want)
					compare("atomic opacity", i, value, want)
				}
				if sample.atomicOpacity[0] != 0 {
					active++
				}
				if tc.name == "atomic-blend" && seen == 0 && sample.atomicOpacity[0] <= 0 {
					t.Fatal("expected the off-window Ti I wing at the first wavelength")
				}
				scan(&want)
				compare("raw line flux", 0, sample.flux, want)
				scan(&want)
				compare("raw normalized flux", 0, sample.normalized, want)
				seen++
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if active == 0 || seen != samples || len(spectrum.Flux) != tc.printed {
				t.Fatalf("unexpected spectrum coverage: %d active samples, %d traced, %d printed", active, seen, len(spectrum.Flux))
			}
			checkPrintedSpectrum(t, dir, spectrum)
			t.Logf("%d selected transitions, %d active samples, %d printed samples per spectrum, maximum relative errors %v", count, active, tc.printed, maxRelative)
		})
	}
}
