// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/molecular"
	"github.com/mssr87/gofant/pfantio"
)

func TestSolarMolecularSpectrumReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_BASELINE")
	if root == "" {
		t.Skip("run reference/pfant/check-handoff.sh for the molecular reference")
	}
	model, opacity, ionization, options := loadSolarSpectrumInputs(t, root)
	full, atom, profile := options.Molecular.Species, options.Atomic, options.Hydrogen
	species, err := pfantio.ReadMolecularCatalog(openReferenceAt(t, root, "MgH.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if len(species) != 1 || species[0].Elements != [2]string{"MG", "H"} ||
		len(species[0].Bands) != 1 || len(species[0].Bands[0].Lines) != 259 {
		t.Fatal("unexpected pinned MgH band")
	}
	var bands, lineCount int
	for _, system := range full {
		bands += len(system.Bands)
		for _, band := range system.Bands {
			lineCount += len(band.Lines)
		}
	}
	if len(full) != 21 || bands != 1060 || lineCount != 1430889 {
		t.Fatalf("unexpected catalog: %d systems, %d bands, %d lines", len(full), bands, lineCount)
	}

	const step = .02
	partial := func() (equilibrium.DissociationResult, error) {
		return equilibrium.SolveDissociation(model, *options.Molecular.Dissociation, options.Molecular.AbundanceOffsetDex)
	}
	for _, tc := range []struct {
		name       string
		start, end float64
		printed    int
		species    []molecular.Species
		wantLines  int
		atom       *AtomicOptions
		hydrogen   *hydrogen.OpticalDepthProfile
	}{
		{"molecular-only", 5177, 5179, 101, species, 6, nil, nil},
		{"molecular-atomic", 5177, 5179, 101, species, 6, atom, nil},
		{"molecular-blue", 4299, 4301, 101, full, 367, atom, nil},
		{"molecular-green", 5177, 5179, 101, full, 485, atom, nil},
		{"molecular-halpha", 6561, 6564, 151, full, 706, atom, profile},
		{"molecular-red", 7053, 7055, 101, full, 446, atom, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			interval := Interval{StartAngstrom: tc.start, EndAngstrom: tc.end, StepAngstrom: step}
			mol := &MolecularOptions{
				Species: tc.species, MicroturbulenceKMS: options.Molecular.MicroturbulenceKMS,
				Dissociation: options.Molecular.Dissociation, AbundanceOffsetDex: options.Molecular.AbundanceOffsetDex,
			}
			selected, err := prepareMolecularLines(model, tc.start, tc.end+step, step, mol, partial)
			if err != nil {
				t.Fatal(err)
			}
			type catalogLine struct{ system, band int }
			var identities []catalogLine
			participants := make(map[[2]string]bool)
			for i, system := range tc.species {
				for j, band := range system.Bands {
					for _, line := range band.Lines {
						radius := line.WingRadius()
						if line.WavelengthAngstrom >= tc.start-radius && line.WavelengthAngstrom <= tc.end+step+radius {
							identities = append(identities, catalogLine{system: i + 1, band: j + 1})
							participants[system.Elements] = true
						}
					}
				}
			}
			if len(identities) != len(selected) || len(selected) != tc.wantLines ||
				(len(tc.species) > 1 && len(participants) < 2) {
				t.Fatalf("unexpected line selection: got %d identities and %d lines across %d molecules",
					len(identities), len(selected), len(participants))
			}
			dir := filepath.Join(root, tc.name)
			trace := bufio.NewReader(openReferenceAt(t, dir, "molecular.trace"))
			scan := func(dst ...any) {
				t.Helper()
				if _, err := fmt.Fscan(trace, dst...); err != nil {
					t.Fatal(err)
				}
			}
			var layers, samples, count int
			scan(&layers, &samples, &count)
			if layers != len(model.Layers) || samples != tc.printed+1 || count != tc.wantLines {
				t.Fatalf("unexpected trace dimensions: %d layers, %d samples, %d selected lines", layers, samples, count)
			}
			seen, active, overlap, hydrogenOverlap := 0, 0, 0, 0
			maxRelative := make(map[string]float64)
			compare := func(name string, layer int, got, want float64) {
				t.Helper()
				relative := math.Abs(got-want) / math.Max(math.Abs(want), 1e-300)
				if math.IsNaN(relative) || relative > 5e-12 {
					t.Fatalf("%s at sample %d layer %d: got %.17g, want %.17g, relative error %.3g", name, seen, layer, got, want, relative)
				}
				maxRelative[name] = max(maxRelative[name], relative)
			}
			for i, line := range selected {
				var identity catalogLine
				var wavelength, strength float64
				scan(&identity.system, &identity.band, &wavelength, &strength)
				if identity != identities[i] || line.offset != wavelength-tc.start+step {
					t.Fatalf("line %d: unexpected system/band %+v or wavelength %g Å", i, identity, wavelength)
				}
				compare("line strength", 0, line.profile.Strength, strength)
				for i, layer := range line.profile.Layers {
					var want float64
					scan(&want)
					compare("molecular population", i, layer.Population, want)
				}
			}
			opts := SpectrumOptions{Flux: options.Flux, Atomic: tc.atom, Molecular: mol, Hydrogen: tc.hydrogen}
			spectrum, err := calculateSpectrum(model, opacity, ionization, interval, opts, func(sample spectrumSample) error {
				var wave, want float64
				scan(&wave)
				if sample.wavelength != wave {
					t.Fatalf("unexpected wavelength at sample %d: got %.17g, want %.17g", seen, sample.wavelength, wave)
				}
				for layer, value := range sample.molecularOpacity {
					scan(&want)
					compare("molecular opacity", layer, value, want)
				}
				if sample.molecularOpacity[0] > 0 {
					active++
					if sample.atomicOpacity[0] > 0 {
						overlap++
						if sample.useHydrogen && seen < tc.printed {
							hydrogenOverlap++
						}
					}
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
			if seen != samples || active == 0 || len(spectrum.Flux) != tc.printed ||
				(tc.atom != nil && overlap == 0) || (tc.hydrogen != nil && hydrogenOverlap != tc.printed) {
				t.Fatalf("unexpected spectrum coverage: %d samples, %d active, %d overlapping with atoms, %d also with hydrogen",
					seen, active, overlap, hydrogenOverlap)
			}
			checkPrintedSpectrum(t, dir, spectrum)
			t.Logf("%d lines across %d molecules, %d active samples, %d with atomic absorption, %d also with hydrogen, max relative errors %v",
				count, len(participants), active, overlap, hydrogenOverlap, maxRelative)
		})
	}
}

func loadSolarSpectrumInputs(t *testing.T, root string) (atmosphere.Model, atmosphere.Opacity, equilibrium.IonizationTable, SpectrumOptions) {
	t.Helper()
	input := os.Getenv("GOFANT_PFANT_GO_INPUT")
	if input == "" {
		input = root
	}
	return loadSpectrumReferenceInputs(t, root, input)
}

func loadSpectrumReferenceInputs(t *testing.T, root, input string) (atmosphere.Model, atmosphere.Opacity, equilibrium.IonizationTable, SpectrumOptions) {
	t.Helper()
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
	dissociation, err := pfantio.ReadDissociationTable(openReferenceAt(t, root, "dissoc.dat"))
	if err != nil {
		t.Fatal(err)
	}
	config, err := pfantio.ReadHydrogenConfig(openReferenceAt(t, root, "main.dat"))
	if err != nil {
		t.Fatal(err)
	}
	abundance := config.Parameters.FeH
	full, err := pfantio.ReadMolecularCatalog(openReferenceAt(t, root, "molecules.dat"))
	if err != nil {
		t.Fatal(err)
	}
	waves, depths, err := pfantio.ReadHydrogenProfile(openReferenceAt(t, input, "Halpha"), len(model.Layers))
	if err != nil {
		t.Fatal(err)
	}
	profile := hydrogen.OpticalDepthProfile{WavelengthsAngstrom: waves, Layers: len(model.Layers), Depth: depths}
	lines, err := pfantio.ReadAtomicTransitions(openReferenceAt(t, root, "atoms.dat"))
	if err != nil {
		t.Fatal(err)
	}
	partitions, err := pfantio.ReadAtomicPartitions(openReferenceAt(t, root, "partit.dat"))
	if err != nil {
		t.Fatal(err)
	}
	abundances, err := pfantio.ReadAtomicAbundances(openReferenceAt(t, root, "abonds.dat"), abundance)
	if err != nil {
		t.Fatal(err)
	}
	atom := &AtomicOptions{
		Transitions: lines, Partitions: partitions, AbundancesPerHydrogen: abundances,
		MicroturbulenceKMS: config.MicroturbulenceKMS, Dissociation: &dissociation, AbundanceOffsetDex: abundance,
	}
	return model, opacity, ionization, SpectrumOptions{
		Flux:     FluxOptions{UseDiskPosition: config.UseDiskPosition, Mu: config.Mu},
		Atomic:   atom,
		Hydrogen: &profile,
		Molecular: &MolecularOptions{
			Species: full, MicroturbulenceKMS: config.MicroturbulenceKMS,
			Dissociation: &dissociation, AbundanceOffsetDex: abundance,
		},
	}
}
