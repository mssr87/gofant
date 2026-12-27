// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's read_mollist.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L5614-L5651

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/mssr87/gofant/molecular"
)

// ReadMolecularCatalogList reads PFANT's mollist.dat and loads each named
// catalog in list order. Blank lines and lines starting with # are ignored.
// Open resolves each name and transfers ownership of the returned reader.
// The caller owns the list reader.
func ReadMolecularCatalogList(r io.Reader, open func(name string) (io.ReadCloser, error)) ([]molecular.Species, error) {
	if r == nil || open == nil {
		return nil, fmt.Errorf("mollist requires a list reader and a catalog opener")
	}
	const maxFiles, maxRows, maxNameBytes = 80, 1000, 256
	scanner := bufio.NewScanner(r)
	var filenames []string
	for line := 1; scanner.Scan(); line++ {
		if line > maxRows {
			return nil, fmt.Errorf("mollist exceeds PFANT's %d row limit", maxRows)
		}
		name := strings.TrimSpace(scanner.Text())
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		if len(name) > maxNameBytes {
			return nil, fmt.Errorf("mollist line %d: catalog name exceeds %d bytes", line, maxNameBytes)
		}
		if len(filenames) == maxFiles {
			return nil, fmt.Errorf("mollist exceeds PFANT's %d catalog limit", maxFiles)
		}
		filenames = append(filenames, name)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read mollist: %w", err)
	}

	var species []molecular.Species
	for _, name := range filenames {
		reader, err := open(name)
		if err != nil {
			return nil, fmt.Errorf("open molecular catalog %q: %w", name, err)
		}
		if reader == nil {
			return nil, fmt.Errorf("open molecular catalog %q: opener returned no reader", name)
		}
		catalog, readErr := ReadMolecularCatalog(reader)
		closeErr := reader.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read molecular catalog %q: %w", name, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close molecular catalog %q: %w", name, closeErr)
		}
		if len(species)+len(catalog) > maxMolecularSpecies {
			return nil, fmt.Errorf("mollist exceeds PFANT's total of %d molecular species", maxMolecularSpecies)
		}
		species = append(species, catalog...)
	}
	return species, nil
}
