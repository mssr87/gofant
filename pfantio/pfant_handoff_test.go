package pfantio_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
)

func TestSolarHAlphaHandoffInputs(t *testing.T) {
	baseline := os.Getenv("GOFANT_PFANT_BASELINE")
	if baseline == "" {
		t.Skip("run reference/pfant/check-handoff.sh to compare the pinned synthesis handoff")
	}
	checkHAlphaHandoffInputs(t, baseline, baseline)
}

func TestArcturusHAlphaHandoffInputs(t *testing.T) {
	baseline := os.Getenv("GOFANT_PFANT_ARCTURUS")
	if baseline == "" {
		t.Skip("run reference/pfant/check-arcturus.sh to compare the pinned Arcturus handoff")
	}
	checkHAlphaHandoffInputs(t, baseline, filepath.Join(baseline, "halpha-window"))
}

func checkHAlphaHandoffInputs(t *testing.T, baseline, profileSetup string) {
	t.Helper()
	gridPath, output := os.Getenv("GOFANT_PFANT_HANDOFF_GRID"), os.Getenv("GOFANT_PFANT_HANDOFF_OUTPUT")
	if gridPath == "" || output == "" {
		t.Fatal("the handoff harness must supply a MARCS grid and a temporary output directory")
	}
	open := func(path string) *os.File {
		t.Helper()
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		return file
	}
	writeMatching := func(name string, got []byte) {
		t.Helper()
		want, err := os.ReadFile(filepath.Join(baseline, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			for i := 0; i < min(len(got), len(want)); i++ {
				if got[i] != want[i] {
					t.Fatalf("%s differs from pinned Fortran at byte %d: Go %#02x, Fortran %#02x", name, i+1, got[i], want[i])
				}
			}
			t.Fatalf("%s has %d bytes, Fortran has %d", name, len(got), len(want))
		}
		if err := os.WriteFile(filepath.Join(output, name), got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s matches byte for byte", name)
	}

	config, err := pfantio.ReadHydrogenConfig(open(filepath.Join(profileSetup, "main.dat")))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pfantio.ReadHydrogenMap(open(filepath.Join(baseline, "hmap.dat")))
	if err != nil {
		t.Fatal(err)
	}
	rows = config.HydrogenLines(rows)
	if len(rows) != 1 || rows[0].Filename != "Halpha" {
		t.Fatalf("expected one selected H-alpha row, got %+v", rows)
	}
	row := rows[0]
	table, err := pfantio.ReadIonizationTable(open(filepath.Join(baseline, "absoru2.dat")))
	if err != nil {
		t.Fatal(err)
	}
	gridFile := open(gridPath)
	info, err := gridFile.Stat()
	if err != nil {
		t.Fatal(err)
	}
	grid, err := pfantio.ReadMOOGrid(gridFile, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	model, opacity, _, err := grid.Grid().InterpolateWithOpacity(config.Parameters, atmosphere.Options{}, grid.ReadOpacity)
	if err != nil {
		t.Fatal(err)
	}

	var modelFile, opacityFile bytes.Buffer
	if err := pfantio.WriteModel(&modelFile, model); err != nil {
		t.Fatal(err)
	}
	if err := pfantio.WriteOpacity(&opacityFile, model, opacity); err != nil {
		t.Fatal(err)
	}
	writeMatching("modeles.mod", modelFile.Bytes())
	writeMatching("modeles.opa", opacityFile.Bytes())

	// The executable pipeline passes binary32 atmosphere fields to hydro2.
	models, err := pfantio.ReadModelGrid(bytes.NewReader(modelFile.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 {
		t.Fatalf("expected one serialized atmosphere, got %d", len(models))
	}
	model = models[0]
	model.Parameters = config.Parameters
	profiles, _, err := hydrogen.CalculateProfilesWithFlux(model, table, []hydrogen.Transition{{
		LowerLevel: row.LowerLevel, UpperLevel: row.UpperLevel,
		CenterAngstrom: row.CenterAngstrom, ExcitationEV: row.ExcitationEV, C1: row.C1,
	}}, hydrogen.ProfileOptions{MicroturbulenceKMS: config.MicroturbulenceKMS}, hydrogen.FluxOptions{
		UseDiskPosition: config.UseDiskPosition, Mu: config.Mu,
	})
	if err != nil {
		t.Fatal(err)
	}
	profile := profiles[0]
	var profileFile bytes.Buffer
	if err := pfantio.WriteHydrogenProfile(&profileFile, model, profile.WavelengthsAngstrom, profile.Depth); err != nil {
		t.Fatal(err)
	}
	writeMatching(row.Filename, profileFile.Bytes())
}
