// SPDX-License-Identifier: GPL-3.0-or-later

package gofant_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
)

func TestArcturusPreparedReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_ARCTURUS")
	if root == "" {
		t.Skip("run reference/pfant/check-arcturus.sh for the saved-atmosphere reference")
	}
	open := func(path string) *os.File {
		t.Helper()
		file, err := os.Open(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		return file
	}
	check := func(name string, got []byte) {
		t.Helper()
		want, err := os.ReadFile(filepath.Join(root, "resume", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			lines, expected := bytes.Split(got, []byte{'\n'}), bytes.Split(want, []byte{'\n'})
			for i := 0; i < min(len(lines), len(expected)); i++ {
				if !bytes.Equal(lines[i], expected[i]) {
					t.Fatalf("%s differs from pinned PFANT at record %d", name, i+1)
				}
			}
			t.Fatalf("%s has %d bytes, expected %d", name, len(got), len(want))
		}
	}
	options, err := gofant.ReadPFANTRunOptions(open("resume/main.dat"))
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := gofant.ReadPFANTPreparedAtmosphere(gofant.PFANTAtmosphereFiles{
		Model: open("modeles.mod"), Opacity: open("modeles.opa"), HydrogenMap: open("hmap.dat"),
		OpenHydrogenProfile: func(name string) (io.ReadCloser, error) {
			return os.Open(filepath.Join(root, "resume", name))
		},
	}, options.Span)
	if err != nil || len(prepared.HydrogenProfiles) != 1 {
		t.Fatalf("load saved atmosphere and H-alpha: %v", err)
	}
	if prepared.Model.FeH == *options.HydrogenMetallicityDex {
		t.Fatal("test must use different model and main.dat metallicities")
	}
	ionization, err := pfantio.ReadIonizationTable(open("absoru2.dat"))
	if err != nil {
		t.Fatal(err)
	}
	model, err := pfantio.ReadModel(open("modeles.mod"))
	if err != nil {
		t.Fatal(err)
	}
	config, err := pfantio.ReadHydrogenConfig(open("resume/main.dat"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := pfantio.ReadHydrogenMap(open("hmap.dat"))
	if err != nil {
		t.Fatal(err)
	}
	entry := config.HydrogenLines(entries)[0]
	profiles, err := hydrogen.CalculateProfiles(model, ionization, []hydrogen.Transition{{
		LowerLevel: entry.LowerLevel, UpperLevel: entry.UpperLevel, CenterAngstrom: entry.CenterAngstrom,
		ExcitationEV: entry.ExcitationEV, C1: entry.C1,
	}}, hydrogen.ProfileOptions{MicroturbulenceKMS: options.MicroturbulenceKMS, MetallicityDex: options.HydrogenMetallicityDex})
	if err != nil {
		t.Fatal(err)
	}
	var profile bytes.Buffer
	if err := pfantio.WriteHydrogenProfileWithParameters(&profile, model, config.Parameters, profiles[0].WavelengthsAngstrom, profiles[0].Depth); err != nil {
		t.Fatal(err)
	}
	check("Halpha", profile.Bytes())

	lines, err := pfantio.ReadLineCatalogs(open("atoms.dat"), open("molecules.dat"), 1)
	if err != nil {
		t.Fatal(err)
	}
	partitions, err := pfantio.ReadAtomicPartitions(open("partit.dat"))
	if err != nil {
		t.Fatal(err)
	}
	abundances, table, err := pfantio.ReadAbundancesAndDissociation(open("abonds.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	inputs := gofant.Inputs{
		Ionization: ionization, AtomicLines: lines.Atomic, AtomicPartitions: partitions, MolecularSpecies: lines.Molecular,
	}
	options.Prepared = prepared
	options.Composition.AbundancesPerHydrogen, options.Composition.Dissociation = abundances, &table
	var flux, continuum, normalized, progress bytes.Buffer
	options.Progress = func(completed, total int) error {
		progress.Reset()
		return pfantio.WriteProgress(&progress, completed, total)
	}
	if err := inputs.WritePFANTSpectrumFiles(t.Context(), options, gofant.PFANTSpectrumOutput{
		Writers: pfantio.SpectrumFileWriters{Line: &flux, Continuum: &continuum, Normalized: &normalized},
	}); err != nil {
		t.Fatal(err)
	}
	check("flux.spec", flux.Bytes())
	check("flux.cont", continuum.Bytes())
	check("flux.norm", normalized.Bytes())
	check("progress.txt", progress.Bytes())
}
