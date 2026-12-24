// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's write_opa routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L4878-L4908

package pfantio

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/atmosphere"
)

// WriteOpacity writes the PFANT .opa text output derived from .moo. The
// .moo payload omits radius, continuum optical depth, temperature, density,
// and microturbulence. Those fields are emitted as zero, matching the
// observed pinned PFANT reference for .moo input.
func WriteOpacity(w io.Writer, model atmosphere.Model, opacity atmosphere.Opacity) error {
	layers, waves := len(model.Layers), len(opacity.WavelengthsAngstrom)
	if layers == 0 || layers > modMaxLayers || waves == 0 || waves > mooWaves ||
		len(opacity.StandardOpacity) != layers || len(opacity.Absorption) != layers*waves ||
		len(opacity.Scattering) != layers*waves {
		return fmt.Errorf("invalid .opa dimensions for %d layers and %d wavelengths", layers, waves)
	}
	out := bufio.NewWriter(w)
	if _, err := fmt.Fprintf(out, " MRXF%5d", layers); err != nil {
		return err
	}
	if err := writeOPAFields(out, []float64{opacity.StandardWavelengthAngstrom}, 1, 10, 2, 'f', false); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "%6d\n", waves); err != nil {
		return err
	}
	if err := writeOPAFields(out, opacity.WavelengthsAngstrom, 10, 11, 2, 'f', true); err != nil {
		return err
	}
	ratios := make([]float64, 2*waves)
	for i, layer := range model.Layers {
		standard := opacity.StandardOpacity[i]
		if !(standard > 0) || math.IsInf(standard, 0) {
			return fmt.Errorf("invalid standard opacity at layer %d: %g", i, standard)
		}
		fields := [...]float64{0, 0, 0, layer.ElectronPressure, layer.GasPressure, 0, 0, standard}
		if err := writeOPAFields(out, fields[:], 8, 11, 4, 'E', true); err != nil {
			return fmt.Errorf("write .opa layer %d: %w", i, err)
		}
		for j := range waves {
			k := i*waves + j
			ratios[2*j] = opacity.Absorption[k] / standard
			ratios[2*j+1] = opacity.Scattering[k] / standard
		}
		if err := writeOPAFields(out, ratios, 6, 11, 4, 'E', true); err != nil {
			return fmt.Errorf("write .opa ratios for layer %d: %w", i, err)
		}
	}
	if err := writeOPAFields(out, opacity.Abundances[:], 10, 8, 3, 'f', false); err != nil {
		return err
	}
	return out.Flush()
}

func writeOPAFields(w *bufio.Writer, values []float64, columns, width, precision int, format byte, indent bool) error {
	var field [32]byte
	for i, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("non-finite .opa value at field %d", i)
		}
		if indent && i%columns == 0 {
			if err := w.WriteByte(' '); err != nil {
				return err
			}
		}
		formatted := strconv.AppendFloat(field[:0], value, format, precision, 64)
		if format == 'E' {
			// Fortran E11.4 omits the E when the exponent has three digits.
			if n := len(formatted); n > 5 && formatted[n-5] == 'E' {
				copy(formatted[n-5:], formatted[n-4:])
				formatted = formatted[:n-1]
			}
		}
		if len(formatted) > width {
			return fmt.Errorf(".opa value %g does not fit in field width %d", value, width)
		}
		if _, err := w.WriteString(strings.Repeat(" ", width-len(formatted))); err != nil {
			return err
		}
		if _, err := w.Write(formatted); err != nil {
			return err
		}
		if (i+1)%columns == 0 || i+1 == len(values) {
			if err := w.WriteByte('\n'); err != nil {
				return err
			}
		}
	}
	return nil
}
