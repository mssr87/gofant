package pfantio

import (
	"fmt"
	"strings"
	"testing"
)

func TestReadIonizationTable(t *testing.T) {
	// Use the legacy field widths, including a short record and an exponent
	// with a D marker. Data after the ionization records belongs to opacity.
	input := fmt.Sprintf("%15s%15s\n%2d%2d\n%6d%16s%s\n%6s%16s%16s\nopacity\n",
		"0.003", "0.1", 1, 0, 1, "8.25", "16.00", "    O1", "1.361D+01", "-5120")
	table, err := ReadIonizationTable(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	metal := table.Metals[0]
	if table.HeliumPerHydrogen != 0.1 || metal.LogAbundance != 8.25 || metal.AtomicMass != 16 {
		t.Fatalf("unexpected composition: %+v", table)
	}
	stage := metal.Ionization[0]
	if stage.EnergyEV != 13.61 || stage.LogPartitionFactor != -0.0512 {
		t.Fatalf("unexpected ionization stage: %+v", stage)
	}
}
