// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from ameru and its pipe partition-function table in PFANT.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L1685-L1844

package hydrogen

import (
	"fmt"
	"math"
	"sort"

	"github.com/mssr87/gofant/atmosphere"
)

func linePopulation(layer atmosphere.Layer, line BroadenedLine) (float64, error) {
	theta := layer.Theta
	if !finite(theta) || theta <= 0 || !finite(layer.ElectronPressure) || layer.ElectronPressure <= 0 {
		return 0, fmt.Errorf("theta and electron pressure must be finite and positive")
	}
	// Unsuffixed Fortran literals are rounded to binary32 before use.
	const (
		ln10    = float64(float32(2.302585))
		temp    = float64(float32(5040.39))
		ion     = float64(float32(31.30364))
		ionBase = float64(float32(1.098794))
		stim    = float64(float32(2.8546e4))
	)
	logPressure := math.Log10(layer.ElectronPressure)
	pressure := math.Exp(ln10 * logPressure)
	ionization := math.Exp(float64(-ion*theta) + 2.5*math.Log(temp/theta) - ionBase)
	neutral := 1 / (1 + ionization/pressure)
	stimulated := 1 - math.Exp(-stim*theta/line.CenterAngstrom)
	partition := 2.0
	if theta < float64(float32(0.7)) && logPressure > -3 {
		logPartition, err := hotPartition(theta, logPressure)
		if err != nil {
			return 0, err
		}
		partition = math.Exp(ln10 * logPartition)
	}
	level := float64(line.LowerLevel)
	return 2 * level * level * neutral * stimulated / partition * math.Pow(10, -line.ExcitationEV*theta), nil
}

func hotPartition(theta, logPressure float64) (float64, error) {
	theta32 := [...]float32{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7}
	var temperatures [7]float64
	for i, value := range theta32 {
		temperatures[i] = float64(value)
	}
	pressures := [...]float64{5, 4, 3, 2, 1, 0, -1, -2, -3}
	table := [7][9]float32{
		{1.43, 1.83, 2.28, 2.77, 3.27, 3.77, 4.27, 4.77, 5.27},
		{0.47, 0.62, 0.91, 1.31, 1.78, 2.26, 2.75, 3.25, 3.76},
		{0.31, 0.32, 0.35, 0.42, 0.61, 0.93, 1.35, 1.82, 2.32},
		{0.30, 0.30, 0.30, 0.31, 0.32, 0.35, 0.44, 0.65, 0.99},
		{0.30, 0.30, 0.30, 0.30, 0.30, 0.30, 0.31, 0.32, 0.36},
		{0.30, 0.30, 0.30, 0.30, 0.30, 0.30, 0.30, 0.30, 0.30},
		{0.30, 0.30, 0.30, 0.30, 0.30, 0.30, 0.30, 0.30, 0.30},
	}
	if theta < temperatures[0] || theta > temperatures[len(temperatures)-1] ||
		logPressure < pressures[len(pressures)-1] || logPressure > pressures[0] {
		return 0, fmt.Errorf("theta %g, log electron pressure %g outside PFANT's hydrogen partition table", theta, logPressure)
	}
	row := sort.Search(len(temperatures), func(i int) bool { return theta <= temperatures[i] })
	col := sort.Search(len(pressures), func(i int) bool { return logPressure >= pressures[i] })
	if theta != temperatures[row] {
		row--
	}
	if logPressure != pressures[col] {
		col--
	}
	// PFANT uses the preceding knot between samples and the knot itself
	// for an exact match. Keep the three-point stencil inside the table.
	row = min(row, len(temperatures)-3)
	col = min(col, len(pressures)-3)

	var values [3]float64
	for i := range values {
		var samples [3]float64
		for j := range samples {
			samples[j] = float64(table[row+i][col+j])
		}
		values[i] = partitionQuadratic(pressures[col:col+3], samples, logPressure)
	}
	return partitionQuadratic(temperatures[row:row+3], values, theta), nil
}

func partitionQuadratic(x []float64, y [3]float64, at float64) float64 {
	offset := at - x[0]
	phi := offset * (at - x[1]) / (x[2] - x[0])
	firstSlope := (y[1] - y[0]) / (x[1] - x[0])
	secondSlope := (y[2] - y[1]) / (x[2] - x[1])
	return y[0] + float64(offset*firstSlope) + float64(phi*(secondSlope-firstSlope))
}
