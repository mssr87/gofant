// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's hjenor, based on Drayson's Voigt approximation.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L1440-L1569

package numerics

import "math"

const sqrtPFANTPi = 0x1.c5bf89853a94dp+0 // sqrt of PFANT's rounded binary32 pi

// Voigt evaluates PFANT's hjenor approximation. Pass nonnegative damping y,
// absolute displacement x in Doppler widths, and positive width in cm.
func Voigt(y, x, width float64) float64 {
	const mesh = float64(float32(.201))
	var value float64
	switch {
	case x < 5 && y <= 1 && x+y < 5:
		node := voigtDawson[int(x/mesh)]
		dx := x - node.x
		u := (((node.d[4]*dx+node.d[3])*dx+node.d[2])*dx+node.d[1])*dx + node.d[0]
		v := 1 - 2*x*u
		y2 := y * y
		const scale = float64(float32(1.128379))
		sum := math.Exp(y2-x*x)*math.Cos(2*x*y)/scale - y*v
		factor := -y
		terms := int(5 + (12.5-x)*float64(float32(.8))*y)
		for i := 2; i <= terms; i += 2 {
			u = (x*v + u) / (-float64(i) / 2)
			v = (x*u + v) / (-float64(i+1) / 2)
			factor = -factor * y2
			sum += v * factor
		}
		value = scale * sum
	case x < 5 && y > 1 && x <= float64(float32(1.85))*(float64(float32(3.6))-y):
		xn := [...]float32{10, 9, 8, 8, 7, 6, 5, 4, 3, 3, 3, 3, 3, 3, 3}
		yn := [...]float32{.6, .6, .6, .5, .4, .4, .3, .3, .3, .3, 1, .9, .8, .7, .7}
		i := int(y + y)
		if y < float64(float32(1.45)) {
			i = int(11 * y)
		}
		j := int(x + x + float64(float32(1.85)))
		terms := int(float64(xn[j-1])*float64(yn[i-1]) + float64(float32(.46)))
		u, v := y, x
		for j := min(16, 21-2*terms); j <= 19; j++ {
			factor := (float64(20-j) / 2) / (u*u + v*v)
			u = y + factor*u
			v = x - factor*v
		}
		value = u / (u*u + v*v) / sqrtPFANTPi
	case !(x < 5 && y <= 1) && y >= 11-.6875*x:
		const node, weight = float64(float32(.7071068)), float64(float32(.2820948))
		y2, left, right := y*y, x-node, x+node
		value = y * (weight/(y2+left*left) + weight/(y2+right*right))
	default:
		const node1, node2 = float64(float32(.5246476)), float64(float32(1.65068))
		const weight1, weight2 = float64(float32(.2562121)), float64(float32(.2588268e-1))
		y2, left, right := y*y, x-node1, x+node1
		farLeft, farRight := x-node2, x+node2
		value = y * (weight1/(y2+left*left) + weight1/(y2+right*right) +
			weight2/(y2+farLeft*farLeft) + weight2/(y2+farRight*farRight))
	}
	return value / (sqrtPFANTPi * width)
}

type dawsonNode struct {
	x float64
	d [5]float64
}

// Initialized once and read-only during evaluations.
var voigtDawson = makeVoigtDawson()

func makeVoigtDawson() [25]dawsonNode {
	const mesh = float64(float32(.201))
	coeff := [...]float32{
		.7093602e-7, -.2518434e-6, .8566874e-6, -.2787638e-5, .866074e-5,
		-.2565551e-4, .7228775e-4, -.1933631e-3, .4899520e-3, -.1173267e-2,
		.2648762e-2, -.5623190e-2, .1119601e-1, -.2084976e-1, .3621573e-1,
		-.5851412e-1, .8770816e-1, -.121664, .15584, -.184, .2,
	}
	var out [25]dawsonNode
	for i := range out {
		x := mesh * (float64(i) + .5)
		c := 4*x*x/25 - 2
		prev, last := 0.0, float64(coeff[0])
		for _, term := range coeff[1:] {
			prev, last = last, c*last-prev+float64(term)
		}
		d0 := x * (last - prev) / 5
		d1 := 1 - 2*x*d0
		d2 := (x*d1 + d0) / -1
		d3 := (x*d2 + d1) / -1.5
		d4 := (x*d3 + d2) / -2
		out[i] = dawsonNode{x, [5]float64{d0, d1, d2, d3, d4}}
	}
	return out
}
