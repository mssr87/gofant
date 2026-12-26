// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"reflect"
	"strings"
	"testing"
)

func TestReadLineCatalogsWorkerLimits(t *testing.T) {
	const atom = "FE1   6555.100\n1.2 -1.6 7D-32 0 0 .1 1 1\n"
	serial, err := ReadLineCatalogs(strings.NewReader(atom), strings.NewReader(testMolecularCatalog), 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{0, 2, 8} {
		got, err := ReadLineCatalogs(strings.NewReader(atom), strings.NewReader(testMolecularCatalog), workers)
		if err != nil || !reflect.DeepEqual(got, serial) {
			t.Fatalf("workers %d: catalogs differ from serial output or failed: %v", workers, err)
		}
	}
	if _, err := ReadLineCatalogs(strings.NewReader(atom), strings.NewReader(testMolecularCatalog), -1); err == nil {
		t.Fatal("expected invalid worker limit to fail")
	}
	if got, err := ReadLineCatalogs(strings.NewReader(atom), strings.NewReader(""), 2); err == nil || got.Atomic != nil {
		t.Fatalf("expected a molecular error and no partial result, got %v", err)
	}
}
