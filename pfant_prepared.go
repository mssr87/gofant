// SPDX-License-Identifier: GPL-3.0-or-later

package gofant

import (
	"fmt"
	"io"
	"math"

	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/internal/hydrogenlines"
	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/synthesis"
)

// PFANTAtmosphereFiles supplies a saved modeles.mod, optional modeles.opa
// and optional hmap.dat. The caller owns those readers. OpenHydrogenProfile
// opens the selected profile files, which the SDK closes after reading.
type PFANTAtmosphereFiles struct {
	Model, Opacity, HydrogenMap io.Reader
	OpenHydrogenProfile         func(string) (io.ReadCloser, error)
}

// ReadPFANTPreparedAtmosphere loads saved PFANT stage outputs for the span.
// Omit HydrogenMap to generate profiles from Inputs.HydrogenLines later.
// An empty map supplies an empty set of saved profiles. When the map selects
// from a catalog, subsequent synthesis must stay within the loaded span.
func ReadPFANTPreparedAtmosphere(files PFANTAtmosphereFiles, span synthesis.Interval) (*PreparedAtmosphere, error) {
	if files.Model == nil {
		return nil, fmt.Errorf("a PFANT modeles.mod reader is required")
	}
	model, err := pfantio.ReadModel(files.Model)
	if err != nil {
		return nil, err
	}
	prepared := &PreparedAtmosphere{Model: model}
	if files.Opacity != nil {
		prepared.Model, prepared.Opacity, err = pfantio.ReadOpacity(files.Opacity, model)
		if err != nil {
			return nil, err
		}
		// hydro2 reads binary model pressures, while pfant uses the rounded
		// pressures from the opacity file when one is supplied.
		prepared.hydrogenModel = &model
	}
	if files.HydrogenMap == nil {
		return prepared, nil
	}
	entries, err := pfantio.ReadHydrogenMap(files.HydrogenMap)
	if err != nil {
		return nil, err
	}
	prepared.HydrogenProfiles = make([]hydrogen.OpticalDepthProfile, 0)
	if len(entries) != 0 {
		if !(span.StartAngstrom > 0 && span.EndAngstrom >= span.StartAngstrom) || math.IsInf(span.EndAngstrom, 0) {
			return nil, fmt.Errorf("saved hydrogen profiles require a valid wavelength span")
		}
		prepared.hydrogenSpan = &span
	}
	config := pfantio.HydrogenConfig{LowerAngstrom: span.StartAngstrom, UpperAngstrom: span.EndAngstrom}
	for _, entry := range config.HydrogenLines(entries) {
		if files.OpenHydrogenProfile == nil {
			return nil, fmt.Errorf("an opener is required for hydrogen profile %q", entry.Filename)
		}
		r, err := files.OpenHydrogenProfile(entry.Filename)
		if err != nil {
			return nil, fmt.Errorf("open hydrogen profile %q: %w", entry.Filename, err)
		}
		if r == nil {
			return nil, fmt.Errorf("open hydrogen profile %q returned a nil reader", entry.Filename)
		}
		layers := len(model.Layers)
		wavelengths, depth, readErr := pfantio.ReadHydrogenProfile(r, layers)
		closeErr := r.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read hydrogen profile %q: %w", entry.Filename, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close hydrogen profile %q: %w", entry.Filename, closeErr)
		}
		if hydrogenlines.Overlaps(wavelengths[0], span.StartAngstrom, span.EndAngstrom) {
			prepared.HydrogenProfiles = append(prepared.HydrogenProfiles, hydrogen.OpticalDepthProfile{
				Layers: layers, WavelengthsAngstrom: wavelengths, Depth: depth,
			})
		}
	}
	return prepared, nil
}
