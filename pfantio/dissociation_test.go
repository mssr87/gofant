// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mssr87/gofant/equilibrium"
)

func TestReadDissociationTable(t *testing.T) {
	const header = "4 100 5D-3 1\n H 1 13.6 2 1 0\nHE 2 24.6 1 2 -1\n C 6 11.2 9 6 -3.6\n O 8 13.6 9 4 -3.3\n"
	molecule := fmt.Sprintf("%3s%5s%11.5e%12.5e%12.5e%12.5e%12.5e2%2d1%2d1\n", "CO", "", 1.2, -3.4, .05, 0.0, -.01, 6, 8)
	table, err := ReadDissociationTable(strings.NewReader(header + molecule + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if table.MaxIterations != 100 || table.Tolerance != .005 || !table.DampUpdates ||
		len(table.Elements) != 4 || table.Elements[2].Symbol != "C" || table.Elements[2].LogAbundanceRelativeToHydrogen != -3.6 ||
		len(table.Molecules) != 1 {
		t.Fatalf("unexpected dissociation table: %+v", table)
	}
	co := table.Molecules[0]
	if co.Name != "CO" || co.Coefficients != [5]float64{1.2, -3.4, .05, 0, -.01} ||
		len(co.Constituents) != 2 || co.Constituents[0] != (equilibrium.DissociationConstituent{AtomicNumber: 6, Count: 1}) ||
		co.Constituents[1] != (equilibrium.DissociationConstituent{AtomicNumber: 8, Count: 1}) {
		t.Fatalf("unexpected molecule: %+v", co)
	}
	if _, err := ReadDissociationTable(strings.NewReader(header + molecule[:70] + "\n")); err == nil {
		t.Fatal("expected an error for a truncated constituent")
	}
}
