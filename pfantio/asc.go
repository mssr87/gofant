// SPDX-License-Identifier: GPL-3.0-or-later
//
// Format derived from PFANT's write_modele_asc.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L4600-L4636

package pfantio

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mssr87/gofant/atmosphere"
)

// WriteModelASC writes the Turbospectrum atmosphere exported by PFANT as
// modeles.asc, including PFANT's fixed reference wavelength and velocity.
func WriteModelASC(w io.Writer, model atmosphere.Model) error {
	title := strings.TrimRight(strings.ReplaceAll(model.Title, "\x00", " "), " ")
	if len(model.Layers) == 0 || len(model.Layers) > modMaxLayers || len(title) > modTitleSize ||
		strings.ContainsAny(title, "\r\n") || math.IsNaN(model.LogGravityCGS) || math.IsInf(model.LogGravityCGS, 0) {
		return fmt.Errorf("invalid PFANT ASCII model metadata")
	}
	gravity := strconv.FormatFloat(model.LogGravityCGS, 'f', 2, 64)
	if len(gravity) > 8 {
		return fmt.Errorf("PFANT ASCII model gravity does not fit its field")
	}
	var output bytes.Buffer
	fmt.Fprintf(&output, "'%s%s'%8d %10s %8s 0 %5s\n",
		strings.Repeat(" ", modTitleSize-len(title)), title, len(model.Layers), "5000.", gravity, "0.")
	for i, layer := range model.Layers {
		if !(layer.Theta > 0 && layer.ElectronPressure > 0 && layer.GasPressure > 0) ||
			math.IsInf(layer.Theta, 0) || math.IsInf(layer.ElectronPressure, 0) || math.IsInf(layer.GasPressure, 0) ||
			math.IsNaN(layer.LogTauRoss) || math.IsInf(layer.LogTauRoss, 0) {
			return fmt.Errorf("invalid PFANT ASCII model values at layer %d", i+1)
		}
		temperature := strconv.FormatFloat(5040/layer.Theta, 'f', 0, 64) + "."
		if len(temperature) > 10 || math.IsInf(5040/layer.Theta, 0) {
			return fmt.Errorf("PFANT ASCII model temperature does not fit at layer %d", i+1)
		}
		fmt.Fprintf(&output, "%15s%10s%15s%15s%15s\n",
			asciiExponent(layer.LogTauRoss, 5), temperature,
			asciiExponent(math.Log10(layer.ElectronPressure), 6), asciiExponent(math.Log10(layer.GasPressure), 6),
			asciiExponent(2, 6))
	}
	return writeSpectrumRecord(w, output.Bytes())
}

// PFANT uses the unscaled Fortran E format, whose mantissa starts with 0.
func asciiExponent(value float64, digits int) string {
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(math.Abs(value), 'E', digits-1, 64), "E")
	power, _ := strconv.Atoi(exponent)
	if value != 0 {
		power++
	}
	sign := ""
	if math.Signbit(value) {
		sign = "-"
	}
	letter := "E"
	if power < -99 || power > 99 {
		letter = ""
	}
	return fmt.Sprintf("%s0.%s%s%+03d", sign, strings.ReplaceAll(mantissa, ".", ""), letter, power)
}
