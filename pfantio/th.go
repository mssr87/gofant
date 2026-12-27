// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from the PFANT hydro2 profile writer.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L645-L661

package pfantio

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/atmosphere"
)

const thMaxWavelengths = 100 // PFANT's MAX_FILETOH_JMAX.

// ReadHydrogenProfile decodes a PFANT .th file into the wavelength and
// layer-major optical depths used by synthesis. The file must have the
// same layer count as the atmosphere.
func ReadHydrogenProfile(r io.Reader, layers int) (wavelengthsAngstrom, depth []float64, err error) {
	scanner := bufio.NewScanner(r)
	lineNumber := 0
	read := func() (string, error) {
		if scanner.Scan() {
			lineNumber++
			return scanner.Text(), nil
		}
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", io.ErrUnexpectedEOF
	}
	if _, err := read(); err != nil {
		return nil, nil, fmt.Errorf("read .th title: %w", err)
	}
	header, err := read()
	if err != nil {
		return nil, nil, fmt.Errorf("read .th layer count: %w", err)
	}
	fileLayers, err := strconv.Atoi(strings.TrimSpace(header[:min(6, len(header))]))
	if err != nil || fileLayers < 1 || fileLayers > modMaxLayers {
		return nil, nil, fmt.Errorf("invalid .th layer count")
	}
	if layers != fileLayers {
		return nil, nil, fmt.Errorf(".th has %d layers, atmosphere has %d", fileLayers, layers)
	}
	header, err = read()
	if err != nil {
		return nil, nil, fmt.Errorf("read .th wavelength count: %w", err)
	}
	waves, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || waves < 1 || waves > thMaxWavelengths {
		return nil, nil, fmt.Errorf("invalid .th wavelength count")
	}
	readFields := func(dst []float64, width, digits int) error {
		for row := 0; row < len(dst); row += 5 {
			count := min(5, len(dst)-row)
			line, err := read()
			if err != nil {
				return fmt.Errorf("read .th line %d: %w", lineNumber+1, err)
			}
			if len(line) < count*width {
				return fmt.Errorf("short .th record at line %d", lineNumber)
			}
			for j := range count {
				value, err := absoruNumber(line[j*width:(j+1)*width], digits)
				if err != nil {
					return fmt.Errorf(".th line %d: %w", lineNumber, err)
				}
				dst[row+j] = value
			}
		}
		return nil
	}

	wavelengthsAngstrom = make([]float64, waves)
	depth = make([]float64, layers*waves)
	if err := readFields(wavelengthsAngstrom, 14, 3); err != nil {
		return nil, nil, err
	}
	for i, wavelength := range wavelengthsAngstrom {
		if wavelength <= 0 || (i > 0 && wavelength <= wavelengthsAngstrom[i-1]) {
			return nil, nil, fmt.Errorf("invalid .th wavelength at index %d", i)
		}
	}
	if err := readFields(depth, 12, 4); err != nil {
		return nil, nil, err
	}
	return wavelengthsAngstrom, depth, nil
}

// WriteHydrogenProfile writes a PFANT .th profile, such as thalpha.
// The header uses the model's metadata. Depth values are dimensionless
// and stored layer-major with wavelength varying fastest.
func WriteHydrogenProfile(w io.Writer, model atmosphere.Model, wavelengthsAngstrom, depth []float64) error {
	return WriteHydrogenProfileWithParameters(w, model, model.Parameters, wavelengthsAngstrom, depth)
}

// WriteHydrogenProfileWithParameters uses the stellar parameters from
// main.dat for the profile header and the supplied model for its title,
// helium abundance, and layer count, as hydro2 does.
func WriteHydrogenProfileWithParameters(w io.Writer, model atmosphere.Model, parameters atmosphere.Parameters, wavelengthsAngstrom, depth []float64) error {
	layers, waves := len(model.Layers), len(wavelengthsAngstrom)
	if layers == 0 || layers > modMaxLayers || waves == 0 || waves > thMaxWavelengths || len(depth) != layers*waves {
		return fmt.Errorf("invalid .th dimensions for %d layers and %d wavelengths", layers, waves)
	}
	if len(model.Title) > modTitleSize || strings.ContainsAny(model.Title, "\x00\r\n") {
		return fmt.Errorf(".th model title must be a single line of at most %d bytes", modTitleSize)
	}

	var out bytes.Buffer
	out.Grow(96 + 15*waves + 13*len(depth))
	out.WriteByte(' ')
	out.WriteString(model.Title)
	out.WriteString(strings.Repeat(" ", modTitleSize-len(model.Title)+2))
	if err := writeTHFixed(&out, parameters.TemperatureK, 6, 0); err != nil {
		return fmt.Errorf(".th effective temperature: %w", err)
	}
	for i, value := range [...]float64{parameters.LogGravityCGS, parameters.FeH, model.HeliumAbundance} {
		out.WriteByte(' ')
		if err := writeTHFixed(&out, value, 6, 2); err != nil {
			return fmt.Errorf(".th model metadata field %d: %w", i+2, err)
		}
	}
	fmt.Fprintf(&out, "\n%6d   0.0   0.0    1.0000  0.0001\n%4d\n", layers, waves)

	var previous float64
	for i, wavelength := range wavelengthsAngstrom {
		// PFANT reads the printed wavelengths back as its interpolation grid.
		rounded, _ := strconv.ParseFloat(strconv.FormatFloat(wavelength, 'f', 3, 64), 64)
		if rounded <= previous {
			return fmt.Errorf(".th wavelength %d must be positive and strictly increasing at printed precision", i)
		}
		if err := writeTHFixed(&out, wavelength, 14, 3); err != nil {
			return fmt.Errorf(".th wavelength %d: %w", i, err)
		}
		previous = rounded
		if i%5 == 4 || i == waves-1 {
			out.WriteByte('\n')
		}
	}
	for i, value := range depth {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf(".th non-finite optical depth at index %d", i)
		}
		writeTHDepth(&out, value)
		if i%5 == 4 || i == len(depth)-1 {
			out.WriteByte('\n')
		}
	}
	_, err := out.WriteTo(w)
	return err
}

func writeTHFixed(out *bytes.Buffer, value float64, width, digits int) error {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("non-finite field")
	}
	field := strconv.FormatFloat(value, 'f', digits, 64)
	if digits == 0 {
		field += "."
	}
	if len(field) > width {
		return fmt.Errorf("value %g exceeds field width %d", value, width)
	}
	out.WriteString(strings.Repeat(" ", width-len(field)))
	out.WriteString(field)
	return nil
}

// writeTHDepth emits Fortran E12.4, whose mantissa is 0.dddd. Asking Go for
// four significant digits before shifting the decimal preserves rounding
// even for values that cross a power of ten or have a subnormal exponent.
func writeTHDepth(out *bytes.Buffer, value float64) {
	var scratch [24]byte
	field := strconv.AppendFloat(scratch[:0], math.Abs(value), 'E', 3, 64)
	exponent, _ := strconv.Atoi(string(field[6:]))
	if value != 0 {
		exponent++
	}
	encoded := [12]byte{' ', ' ', '0', '.', field[0], field[2], field[3], field[4], 'E'}
	if math.Signbit(value) {
		encoded[1] = '-'
	}
	sign := byte('+')
	if exponent < 0 {
		sign, exponent = '-', -exponent
	}
	encoded[9] = sign
	if exponent >= 100 {
		encoded[8] = sign
		encoded[9] = '0' + byte(exponent/100)
	}
	encoded[10] = '0' + byte(exponent/10%10)
	encoded[11] = '0' + byte(exponent%10)
	out.Write(encoded[:])
}
