// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's hjen and ft.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L44-L106
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1830-L1865

package hydrogen

import (
	"math"
	"sort"
)

// PFANT computes sqrt in binary64 after evaluating acos(-1.) in binary32.
const sqrtPFANTPi = 0x1.c5bf89853a94dp+0

type voigtTable struct {
	coreX [41]float64
	coreY [41]float64
	wingX [43]float64
	wingY [43]float64
}

func newVoigtTable() voigtTable {
	core := [...]float32{
		-1.128380, -1.105960, -1.040480, -0.937030, -0.803460,
		-0.649450, -0.485520, -0.321920, -0.167720, -0.030120,
		0.085940, 0.177890, 0.245370, 0.289810, 0.313940,
		0.321300, 0.315730, 0.300940, 0.280270, 0.256480,
		0.231726, 0.207528, 0.184882, 0.164341, 0.146128,
		0.130236, 0.116515, 0.104739, 0.094653, 0.086005,
		0.078565, 0.072129, 0.066526, 0.061615, 0.057281,
		0.053430, 0.049988, 0.046894, 0.044098, 0.041561,
		0.039250,
	}
	wing := [...]float32{
		0.0440980, 0.0392500, 0.0351950, 0.0317620, 0.0288240,
		0.0262880, 0.0240810, 0.0221460, 0.0204410, 0.0189290,
		0.0175820, 0.0163750, 0.0152910, 0.0143120, 0.0134260,
		0.0126200, 0.0118860, 0.0112145, 0.0105990, 0.0100332,
		0.0095119, 0.0090306, 0.0085852, 0.0081722, 0.0077885,
		0.0074314, 0.0070985, 0.0067875, 0.0064967, 0.0062243,
		0.0059688, 0.0057287, 0.0055030, 0.0052903, 0.0050898,
		0.0049006, 0.0047217, 0.0045526, 0.0043924, 0.0042405,
		0.0040964, 0.0039595, 0.0038308,
	}

	var table voigtTable
	table.wingX[0] = float64(float32(3.8))
	for i, value := range core {
		table.coreY[i] = float64(value)
		if i > 0 {
			table.coreX[i] = table.coreX[i-1] + float64(float32(0.1))
		}
	}
	for i, value := range wing {
		table.wingY[i] = float64(value)
		if i > 0 {
			table.wingX[i] = table.wingX[i-1] + float64(float32(0.2))
		}
	}
	return table
}

// profile evaluates PFANT's Hjerting approximation of the Voigt profile,
// which combines thermal Doppler broadening with resonance damping.
func (table *voigtTable) profile(damping, v, width float64) float64 {
	switch {
	case v > 12:
		w := 1 / (2 * float64(v*v))
		inner := 1 + float64(7*w)
		middle := 3 + float64(float64(15*w)*inner)
		h1 := 2 * w * (1 + float64(w*middle)) / sqrtPFANTPi
		return damping * h1 / (sqrtPFANTPi * width)
	case v > float64(float32(3.9)):
		h1 := quadraticSample(table.wingX[:], table.wingY[:], v)
		return damping * h1 / (sqrtPFANTPi * width)
	default:
		h1 := quadraticSample(table.coreX[:], table.coreY[:], v)
		return (math.Exp(-float64(v*v)) + float64(damping*h1)) / (sqrtPFANTPi * width)
	}
}

// quadraticSample implements ft's three-sample interpolation on an increasing
// grid, including extrapolation from either end triplet.
func quadraticSample(x, y []float64, at float64) float64 {
	return quadraticSampleAt(x, y, at, sort.SearchFloat64s(x, at))
}

func quadraticSampleAt(x, y []float64, at float64, i int) float64 {
	if i < len(x) && at == x[i] {
		return y[i]
	}
	i = min(max(i, 1), len(x)-2)
	t0, t1, t2 := at-x[i-1], at-x[i], at-x[i+1]
	u0, u1, u2 := x[i+1]-x[i-1], x[i+1]-x[i], x[i]-x[i-1]
	a, b, c := t0/u0, t1/u1, t2/u2
	d, e := t0/u1, t1/u0
	upper := float64(float64(y[i+1]*a) * b)
	middle := float64(float64(y[i]*d) * c)
	lower := float64(float64(y[i-1]*e) * c)
	return upper - middle + lower
}
