// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's read_opa routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L4821-L4875

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/mssr87/gofant/atmosphere"
)

// ReadOpacity reads a PFANT modeles.opa file and combines it with a model
// from modeles.mod. PFANT's synthesis uses the electron and gas pressures
// printed in the opacity file. The returned model owns its layer data.
func ReadOpacity(r io.Reader, model atmosphere.Model) (atmosphere.Model, atmosphere.Opacity, error) {
	scanner := bufio.NewScanner(r)
	scanner.Split(bufio.ScanWords)
	take := func() (string, error) {
		if scanner.Scan() {
			return scanner.Text(), nil
		}
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", io.ErrUnexpectedEOF
	}
	integer := func() (int, error) {
		field, err := take()
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(field)
	}
	number := func() (float64, error) {
		field, err := take()
		if err != nil {
			return 0, err
		}
		return absoruNumber(field, 0)
	}

	magic, err := take()
	if err != nil || magic != "MRXF" {
		return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("invalid PFANT opacity header")
	}
	layers, err := integer()
	if err != nil || layers <= 0 || layers > modMaxLayers || layers != len(model.Layers) {
		return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("invalid .opa layer count for model with %d layers", len(model.Layers))
	}
	standard, err := number()
	if err != nil || standard <= 0 {
		return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("invalid .opa standard wavelength")
	}
	waves, err := integer()
	if err != nil || waves <= 0 || waves > mooWaves {
		return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("invalid .opa wavelength count")
	}
	opacity := atmosphere.Opacity{
		StandardWavelengthAngstrom: standard,
		WavelengthsAngstrom:        make([]float64, waves),
		StandardOpacity:            make([]float64, layers),
		Absorption:                 make([]float64, layers*waves),
		Scattering:                 make([]float64, layers*waves),
	}
	for i := range opacity.WavelengthsAngstrom {
		value, err := number()
		if err != nil || value <= 0 || (i > 0 && value <= opacity.WavelengthsAngstrom[i-1]) {
			return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("invalid .opa wavelength at index %d", i)
		}
		opacity.WavelengthsAngstrom[i] = value
	}
	model.Layers = slices.Clone(model.Layers)
	for i := range model.Layers {
		var fields [8]float64
		for j := range fields {
			fields[j], err = number()
			if err != nil {
				return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("read .opa layer %d: %w", i, err)
			}
		}
		model.Layers[i].ElectronPressure, model.Layers[i].GasPressure = fields[3], fields[4]
		standardOpacity := fields[7]
		if standardOpacity <= 0 {
			return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("invalid .opa standard opacity at layer %d", i)
		}
		opacity.StandardOpacity[i] = standardOpacity
		for j := range waves {
			absorption, absErr := number()
			scattering, scaErr := number()
			if absErr != nil || scaErr != nil {
				return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("invalid .opa coefficient at layer %d, wavelength %d", i, j)
			}
			k := i*waves + j
			opacity.Absorption[k] = absorption * standardOpacity
			opacity.Scattering[k] = scattering * standardOpacity
		}
	}
	for i := range opacity.Abundances {
		opacity.Abundances[i], err = number()
		if err != nil {
			return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("read .opa abundance %d: %w", i, err)
		}
	}
	if opacity.Abundances[0] == 0 {
		return atmosphere.Model{}, atmosphere.Opacity{}, fmt.Errorf("missing hydrogen abundance in .opa")
	}
	return model, opacity, nil
}
