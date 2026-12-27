// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/mssr87/gofant/molecular"
)

func TestMolecularCatalogImportAndWrite(t *testing.T) {
	band := molecular.VibrationalConstants{OmegaE: 2000, BE: 2}.Band(0, .8, 1)
	options := MolecularImportOptions{
		Species: molecular.Species{
			Name: "Test diatomic system", Elements: [2]string{"O", "H"}, OscillatorStrength: 1,
			DissociationEV: 4, MassAMU: 17, ComponentMassAMU: [2]float64{16, 1},
			ComponentPartition: [2]float64{3, 2}, Symmetry: 1,
		},
		Bands:     map[VibrationalBand]molecular.Band{{}: band},
		LowerSpin: .5, SigmaToSigma: true,
	}
	if band.VibrationalTermPerCM != 0 || band.RotationalPerCM != 2 {
		t.Fatalf("unexpected ground-state constants: %+v", band)
	}
	kurucz := fmt.Sprintf("%10.4f%7.3f%5.1f%10.3f%5.1f%11.3f%4dX00e1   A00e1   %2d\n",
		516.125, -2., 2.5, 0., 3.5, 20000., 108, 16)
	hitran := []byte(strings.Repeat(" ", 160))
	for index, value := range map[int]string{
		0: "131", 3: " 2000.000000", 25: " 2.000E+00", 67: "       X1/2   0",
		82: "       X1/2   0", 113: "RR  2.5", 145: "     8.0", 153: "    6.0",
	} {
		copy(hitran[index:], value)
	}
	plez := "'0107.000014' 1 1\n'NH synthetic'\n" +
		"5161.25 0.0 -2.0 0.0 8 1.0 'R 0 3.5 e 1 - 0 2.5 e 1'\n"

	for _, tc := range []struct {
		name, input string
		read        func(io.Reader, MolecularImportOptions) (molecular.Species, error)
		wave, sj    float64
	}{
		{"Kurucz", kurucz, ImportKuruczMolecularCatalog, 5161.25, .01 / 12},
		{"TurboSpectrum", plez, ImportTurboSpectrumMolecularCatalog, 5161.25, .01 / 12},
		{"HITRAN", string(hitran), func(r io.Reader, opts MolecularImportOptions) (molecular.Species, error) {
			return ImportHITRANMolecularCatalog(r, opts, false)
		}, 49986.36934549974, 4.996666666666667e-7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			species, err := tc.read(strings.NewReader(tc.input), options)
			if err != nil {
				t.Fatal(err)
			}
			if len(species.Bands) != 1 || len(species.Bands[0].Lines) != 1 {
				t.Fatalf("unexpected species: %+v", species)
			}
			line := species.Bands[0].Lines[0]
			if math.Abs(line.WavelengthAngstrom-tc.wave) > 1e-10 || math.Abs(line.HonlLondon/tc.sj-1) > 1e-14 || line.J != 2.5 {
				t.Fatalf("invalid transition: %+v, want wavelength %.14g and strength %.14g", line, tc.wave, tc.sj)
			}
			var file bytes.Buffer
			if err := WriteMolecularCatalog(&file, []molecular.Species{species}); err != nil {
				t.Fatal(err)
			}
			decoded, err := ReadMolecularCatalog(&file)
			if err != nil || len(decoded) != 1 || !reflect.DeepEqual(decoded[0], species) {
				t.Fatalf("catalog did not round trip: %+v, %v", decoded, err)
			}
		})
	}
}

func TestImportOldKuruczMolecularCatalogWithSuppliedStrength(t *testing.T) {
	row := fmt.Sprintf("%10.3f%5.1f%5.1f%02d%02dX00e1   A00e1\n", 5161.25, 2.5, 3.5, 1, 8)
	options := MolecularImportOptions{Bands: map[VibrationalBand]molecular.Band{{}: {}}}
	if _, err := ImportKuruczMolecularCatalog(strings.NewReader(row), options); err == nil {
		t.Fatal("legacy Kurucz input without a strength function should fail")
	}
	options.LineStrength = func(line MolecularImportLine) (float64, error) {
		if line.Branch != "R" || line.LowerSpinLabel != "1" || line.UpperJ != 3.5 {
			t.Fatalf("unexpected transition metadata: %+v", line)
		}
		return .25, nil
	}
	species, err := ImportKuruczMolecularCatalog(strings.NewReader(row), options)
	if err != nil {
		t.Fatal(err)
	}
	if got := species.Bands[0].Lines[0].HonlLondon; got != .25 {
		t.Errorf("supplied strength = %g, want .25", got)
	}
}
