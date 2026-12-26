// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"math"
	"strings"
	"testing"
)

const testMolecularCatalog = "1\nMgH\n2\nMgH # MG,H # 0,0|1,0\n" +
	".2 1.27 25 24 1 1.2 2 0 0\n\n.5\n" +
	".9\n.2\n" + // PFANT list-directed continuation across records.
	"0 1000\n5 4\n300 310\n1 .75\n" +
	"5178.00 .14 .5 P 1\n5178.50,1D-1 ! continued\n1.5 R 9\n"

func TestReadMolecularCatalogBands(t *testing.T) {
	systems, err := ReadMolecularCatalog(strings.NewReader(testMolecularCatalog))
	if err != nil {
		t.Fatal(err)
	}
	species := systems[0]
	if len(systems) != 1 || species.Elements != [2]string{"MG", "H"} || len(species.Bands) != 2 {
		t.Fatalf("invalid species: %+v", species)
	}
	band := species.Bands[1]
	wantDistortion := 310 * float64(float32(1e-6))
	if band.FranckCondon != .2 || band.VibrationalTermPerCM != 1000 || band.RotationalPerCM != 4 ||
		math.Abs(band.CentrifugalDistortionPerCM-wantDistortion) > 1e-16 || band.Scale != .75 ||
		len(band.Lines) != 1 || band.Lines[0].WavelengthAngstrom != 5178.5 || band.Lines[0].J != 1.5 || band.Lines[0].HonlLondon != .1 {
		t.Fatalf("invalid second band: %+v", band)
	}
	if _, err := ReadMolecularCatalog(strings.NewReader(strings.Replace(testMolecularCatalog, "P 1", "P 9", 1))); err == nil {
		t.Fatal("expected a premature end-of-species error")
	}
}
