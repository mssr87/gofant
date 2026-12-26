// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestReadAtomicTransitions(t *testing.T) {
	catalog := "FE1   6555.100\n1.2 -1.6 7D-32 0 0 .1 1 0\n" +
		"TI2   6555.200\n.6 -1.3 0 0 1e-8 .5 1 1\n"
	lines, err := ReadAtomicTransitions(strings.NewReader(catalog))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Element != "FE" || lines[0].WavelengthAngstrom != 6555.1 ||
		lines[0].HydrogenBroadening != 7e-32 || lines[0].WingRadius() <= .1 ||
		lines[1].Element != "TI" || lines[1].IonizationStage != 2 || lines[1].WingRadius() != .5 {
		t.Fatalf("unexpected catalog: %+v", lines)
	}
	if _, err := ReadAtomicTransitions(strings.NewReader(strings.ReplaceAll(catalog, "TI2", "TI3"))); err == nil {
		t.Fatal("expected unsupported ionization stage to fail")
	}
}

func TestReadAtomicPartitionsAndAbundances(t *testing.T) {
	var rows strings.Builder
	fmt.Fprintf(&rows, "%2s%5.2f%5.2f%3d%10.2f%10.2f%10.2f\n", "FE", .4, .05, 3, 55.85, 7.9, 16.2)
	for i := 1; i <= 9; i++ {
		fmt.Fprintf(&rows, "%6d", i*1000)
	}
	rows.WriteString("\n" + strings.Repeat(" ", 79) + "1\n")
	tables, err := ReadAtomicPartitions(strings.NewReader(rows.String()))
	if err != nil {
		t.Fatal(err)
	}
	fe := tables["FE"]
	if len(tables) != 1 || fe.AtomicMass != 55.85 || fe.StepTheta != .05 ||
		!slices.Equal(fe.LogPartition[0], []float64{.1, .4, .7}) ||
		!slices.Equal(fe.LogPartition[2], []float64{.3, .6, .9}) {
		t.Fatalf("unexpected partition table: %+v", tables)
	}
	abundance, err := ReadAtomicAbundances(strings.NewReader(" FE 7.500\n1\n"), -.5)
	if err != nil {
		t.Fatal(err)
	}
	if len(abundance) != 1 || math.Abs(abundance["FE"]/1e-5-1) > 1e-15 {
		t.Fatalf("unexpected abundances: %+v", abundance)
	}
}
