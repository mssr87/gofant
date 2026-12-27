// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestReadAbundancesWithAutomaticDissociation(t *testing.T) {
	var input strings.Builder
	for _, symbol := range []string{"HE", "C", "N", "O", "A", "NA", "MG", "AL", "SI", "P", "S", "CA", "SC", "TI", "FE", "NI", "CU", "F"} {
		abundance := "7.25"
		switch symbol {
		case "A":
			abundance = "6.50"
		case "C":
			abundance = "8.4312"
		case "O":
			abundance = "-99.0"
		}
		fmt.Fprintf(&input, "0%2s%6s\n", symbol, abundance)
	}
	input.WriteString("1\n")

	ratios, table, err := ReadAbundancesAndDissociation(strings.NewReader(input.String()), nil)
	if err != nil {
		t.Fatal(err)
	}
	wantRatios, err := ReadAtomicAbundances(strings.NewReader(input.String()), 0)
	if err != nil || !reflect.DeepEqual(ratios, wantRatios) {
		t.Fatalf("atomic abundances changed: %v", err)
	}
	if len(table.Elements) != 18 || len(table.Molecules) != 38 ||
		table.MaxIterations != 100 || table.Tolerance != .005 || table.DampUpdates {
		t.Fatal("unexpected PFANT template dimensions or solver controls")
	}
	for i, want := range map[int]struct {
		symbol    string
		abundance float64
	}{
		0: {"H", 0},
		2: {"C", -3.5688},
		4: {"O", -99.99},
		5: {"A", -5.5},
	} {
		element := table.Elements[i]
		if element.Symbol != want.symbol || element.LogAbundanceRelativeToHydrogen != want.abundance {
			t.Errorf("element %d = %+v, want %s at %g dex", i, element, want.symbol, want.abundance)
		}
	}
	withoutA := strings.Replace(input.String(), "0 A  6.50\n", "", 1)
	if _, _, err := ReadAbundancesAndDissociation(strings.NewReader(withoutA), nil); err == nil || !strings.Contains(err.Error(), "requires A ") {
		t.Fatalf("missing PFANT A entry should fail even if F is present: %v", err)
	}
}

func TestReadAbundancesWithExplicitDissociation(t *testing.T) {
	const atomic = "0 C  8.43\n1\n"
	const explicit = "4 100 .005 1\n H 1 13.6 2 1 0\nHE 2 24.6 1 2 -1\n C 6 11.2 9 6 -3.5\n O 8 13.6 9 4 -3.3\n\n"
	_, table, err := ReadAbundancesAndDissociation(strings.NewReader(atomic), strings.NewReader(explicit))
	if err != nil {
		t.Fatal(err)
	}
	want, err := ReadDissociationTable(strings.NewReader(explicit))
	if err != nil || !reflect.DeepEqual(table, want) {
		t.Fatalf("explicit dissociation table changed: %v", err)
	}
	if _, _, err := ReadAbundancesAndDissociation(strings.NewReader(atomic), strings.NewReader("bad")); err == nil {
		t.Fatal("invalid explicit table should return an error")
	}
}
