// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestReadMolecularCatalogList(t *testing.T) {
	const list = "   # comment\r\n\r\n second catalog.dat \n\tfirst#catalog.dat\nsecond catalog.dat\n"
	wantOrder := []string{"second catalog.dat", "first#catalog.dat", "second catalog.dat"}
	wantNames := []string{"second catalog.dat", "first-catalog.dat", "second catalog.dat"}
	var opened, closed []string
	catalogs, err := ReadMolecularCatalogList(strings.NewReader(list), func(name string) (io.ReadCloser, error) {
		if len(opened) != len(closed) {
			t.Fatal("previous catalog was still open")
		}
		opened = append(opened, name)
		return &molecularTestReader{
			Reader: strings.NewReader(strings.Replace(testMolecularCatalog, "MgH #", strings.ReplaceAll(name, "#", "-")+" #", 1)),
			close:  func() { closed = append(closed, name) },
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, species := range catalogs {
		names = append(names, species.Name)
	}
	if !slices.Equal(opened, wantOrder) || !slices.Equal(closed, wantOrder) || !slices.Equal(names, wantNames) {
		t.Fatalf("opened %q, closed %q, species %q, want order %q and names %q", opened, closed, names, wantOrder, wantNames)
	}
}

func TestReadMolecularCatalogListErrors(t *testing.T) {
	missing := errors.New("catalog missing")
	result, err := ReadMolecularCatalogList(strings.NewReader("missing.dat"), func(string) (io.ReadCloser, error) {
		return nil, missing
	})
	if result != nil || !errors.Is(err, missing) || !strings.Contains(err.Error(), "missing.dat") {
		t.Fatalf("unexpected missing catalog result: %v, %v", result, err)
	}
	closed := false
	result, err = ReadMolecularCatalogList(strings.NewReader("invalid.dat\nnever-opened.dat"), func(name string) (io.ReadCloser, error) {
		if name != "invalid.dat" {
			t.Fatalf("opened %q after an invalid catalog", name)
		}
		return &molecularTestReader{Reader: strings.NewReader("invalid"), close: func() { closed = true }}, nil
	})
	if result != nil || err == nil || !strings.Contains(err.Error(), "invalid.dat") || !closed {
		t.Fatalf("unexpected invalid catalog result: %v, %v, closed %t", result, err, closed)
	}
}

type molecularTestReader struct {
	io.Reader
	close func()
}

func (r *molecularTestReader) Close() error {
	r.close()
	return nil
}
