// SPDX-License-Identifier: GPL-3.0-or-later

package gofant_test

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/molecular"
	"github.com/mssr87/gofant/pfantio"
)

func TestReadPFANTRunPrefersMolecularList(t *testing.T) {
	var catalog bytes.Buffer
	err := pfantio.WriteMolecularCatalog(&catalog, []molecular.Species{
		{Name: "CH reference", Elements: [2]string{"C", "H"}, Bands: []molecular.Band{
			{Lines: []molecular.Transition{{WavelengthAngstrom: 4830, HonlLondon: .5, J: 3}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"main.dat":     mainConfigFixture,
		"absoru2.dat":  fmt.Sprintf("%15s%15s\n%2d%2d\n%6d%16s%s\n%6s%16s%16s\n", "0.003", "0.1", 1, 0, 1, "8.25", "16.00", "    O1", "13.61", "0"),
		"mollist.dat":  "lines/CH.dat\n",
		"lines/CH.dat": catalog.String(),
		"abonds.dat":   "0 C  8.43\n1\n",
		"dissoc.dat":   "4 100 .005 1\n H 1 13.6 2 1 0\nHE 2 24.6 1 2 -1\n C 6 11.2 9 6 -3.5\n O 8 13.6 9 4 -3.3\n\n",
	}
	var opened, closed []string
	inputs, options, err := gofant.ReadPFANTRun(gofant.PFANTRunFiles{
		SkipHydrogen: true, SkipAtomic: true,
		Open: func(name string) (io.ReadCloser, error) {
			opened = append(opened, name)
			data, ok := files[name]
			if !ok {
				return nil, fs.ErrNotExist
			}
			return trackedPFANTReader{Reader: strings.NewReader(data), close: func() {
				closed = append(closed, name)
			}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"main.dat", "absoru2.dat", "mollist.dat", "lines/CH.dat", "abonds.dat", "dissoc.dat"}
	if !reflect.DeepEqual(opened, want) || len(closed) != len(want) {
		t.Fatalf("opened %v, closed %v", opened, closed)
	}
	if len(inputs.MolecularSpecies) != 1 || inputs.MolecularSpecies[0].Name != "CH reference" ||
		len(inputs.HydrogenLines) != 0 || len(inputs.AtomicLines) != 0 || options.Composition.Dissociation == nil {
		t.Fatal("unexpected prepared inputs")
	}
}

type trackedPFANTReader struct {
	io.Reader
	close func()
}

func (r trackedPFANTReader) Close() error {
	r.close()
	return nil
}
