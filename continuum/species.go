// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's tempa and athyhe for hydro2.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L6739-L7341

package continuum

import (
	"fmt"
	"math"
)

func speciesOpacity(theta, wavelength float64, boundHydrogen []float64, hydrogenStart int, hydro2 bool) ([6]float64, error) {
	var opacity [6]float64
	wl := wavelength
	hcbkt := single(0.2854306e-3) * theta * single(1e8)
	u := hcbkt / wl
	stimulated := 1.0
	if u < 100 {
		stimulated = 1 - math.Exp(-u)
	}
	stimulatedCube := stimulated / ((u * u) * u)
	if theta >= single(.3) {
		opacity[0] = negativeHydrogenOpacity(theta, wl)
	}
	if theta >= .5 && wl >= 3040 {
		d := single(911.27) / wl
		opacity[1] = (((single(.09319)*theta+single(2.857)-single(.9316)/theta)/d-
			(single(2.6)*theta+single(6.831)-single(4.993)/theta))/d +
			(single(35.29)*theta - single(9.804) - single(10.62)/theta) -
			(single(74.52)*theta-single(62.48)+single(.4679)/theta)*d) * single(1e-29)
	}
	if theta >= .25 {
		opacity[2] = molecularIonOpacity(theta, wl, hydro2)
	}
	thetaCube := (theta * theta) * theta
	ah := single(.2429272e-12) * thetaCube
	if theta <= single(1.4) {
		gaunt, err := freeGaunt(theta, u)
		if err != nil {
			return opacity, err
		}
		ground := single(1.096788e-3) * hcbkt
		sum := 0.0
		for i, weight := range boundHydrogen {
			level := float64(hydrogenStart + i + 1)
			sum += float64(weight * (math.Exp(ground/(level*level)-ground) / ((level * level) * level)))
		}
		last := math.Exp(ground/400-ground) / 8000 * 8000
		b := sum + (last-float64((1-gaunt)*math.Exp(-ground)))/(2*ground)
		opacity[3] = ah * b * stimulatedCube
	}
	if theta <= single(.3) {
		ground := single(4.389087e-3) * hcbkt
		start, _ := edgeIndex(ionizedHeliumEdges[:], wl)
		sum := 0.0
		for j := start; j < 19; j++ {
			level := float64(j + 1)
			sum += math.Exp(ground/(level*level)-ground) / ((level * level) * level)
		}
		last := math.Exp(ground/400-ground) / 8000 * 8000
		opacity[4] = (16 * ah) * (sum + last/(2*ground)) * stimulatedCube
	}
	if theta <= single(.8) {
		opacity[5] = neutralHeliumOpacity(wl, hcbkt, thetaCube, stimulated, stimulatedCube)
	}
	return opacity, nil
}

func negativeHydrogenOpacity(theta, wavelength float64) float64 {
	wl := wavelength
	wlm := wl / 1e3
	bound := 0.0
	if wl <= 16419 {
		var coefficient float64
		if wl <= 14200 {
			coefficient = (((single(5.95244e-4)*wlm-single(.0204842))*wlm+single(.164790))*wlm+single(.178708))*wlm + single(.680133e-2)
		} else {
			tail := single(16.149) - wlm
			coefficient = ((single(.273236e-2)*tail-single(.411288e-1))*tail+single(.220190))*(tail*tail) + single(.269818)
		}
		stimulated := 1 - math.Exp(-theta*single(28.54310e3)/wl)
		bound = coefficient * single(.4158) * math.Pow(theta, 2.5) * math.Exp(single(1.726)*theta) * stimulated
	}
	free := (wl/1e6)*(((-single(5.939)*theta+single(11.934))*theta-single(3.2062))+
		wlm*((-single(.34592)*theta+single(7.0355))*theta-single(.40192))) +
		((single(.027039)*theta-single(.011493))*theta + single(.0053666))
	return bound + free
}

func molecularIonOpacity(theta, wavelength float64, hydro2 bool) float64 {
	target := 1e8 / wavelength
	if target < single(molWavenumber[0]) || target > single(molWavenumber[len(molWavenumber)-1]) {
		return 0
	}
	bkt := single(3.19286e-2) / theta
	sample := func(i int) float64 {
		x, y := single(molPotential1[i])/bkt, -single(molPotential2[i])/bkt
		if !hydro2 || y > -38 {
			return single(.00251) * single(molGradient[i]) * (math.Exp(x) - math.Exp(y))
		}
		if x > -38 {
			return single(.00251) * single(molGradient[i]) * math.Exp(x)
		}
		return 0
	}
	for i, value := range molWavenumber {
		upper := single(value)
		if math.Abs(target-upper) <= .5 {
			return sample(i)
		}
		if target < upper {
			lower := single(molWavenumber[i-1])
			a, b := sample(i-1), sample(i)
			return (float64(a*upper) - float64(b*lower) + float64((b-a)*target)) / (upper - lower)
		}
	}
	return 0
}

func freeGaunt(theta, u float64) (float64, error) {
	gconst := single(31.3213) * theta
	sum := 0.0
	for k, node := range laguerreNodes {
		yy := single(node)
		rho := math.Sqrt(1 + u/yy)
		var value float64
		switch {
		case rho == 1:
		case rho < single(1.01):
			value = single(.5513289) * math.Log(2/(rho-1))
		case rho > single(1.8):
			parameter := (rho - 1) * math.Sqrt(gconst/(yy+u))
			a := math.Pow(parameter, -single(.6666667))
			value = (-single(.01312)*a+single(.21775))*a + 1
		default:
			eta := single(.2171473) * math.Log(gconst/(yy+u))
			if eta < single(gauntEta[0]) || eta > single(gauntEta[len(gauntEta)-1]) {
				return 0, fmt.Errorf("free-free Gaunt factor is outside the tabulated eta range")
			}
			r, rLower, rUpper, rWidth, rKnot := gauntInterval(gauntRho[:], rho)
			e, eLower, eUpper, eWidth, eKnot := gauntInterval(gauntEta[:], eta)
			if rKnot && eKnot {
				value = single(gauntFreeTable[e][r])
				break
			}
			previousR, previousE := max(0, r-1), max(0, e-1)
			lower := float64(single(gauntFreeTable[previousE][previousR])*rLower) + float64(single(gauntFreeTable[previousE][r])*rUpper)
			upper := float64(single(gauntFreeTable[e][r])*rUpper) + float64(single(gauntFreeTable[e][previousR])*rLower)
			value = (float64(lower*eLower) + float64(upper*eUpper)) / rWidth / eWidth
		}
		sum += float64(value * single(laguerreWeights[k]))
	}
	return sum, nil
}

func gauntInterval(grid []float32, value float64) (upper int, lowerWeight, upperWeight, width float64, atKnot bool) {
	for i, knot := range grid {
		x := single(knot)
		if math.Abs(value-x) <= single(1e-4) {
			return i, x - value, 1, 1, true
		}
		if value < x && i > 0 {
			left := single(grid[i-1])
			return i, x - value, value - left, x - left, false
		}
	}
	last := len(grid) - 1
	return last, 0, 1, 1, true
}

func neutralHeliumOpacity(wl, hcbkt, thetaCube, stimulated, stimulatedCube float64) float64 {
	metastable := 0.0
	if wl-single(heliumEdgesLow[4]) <= .5 {
		first, _ := edgeIndex(heliumEdgesLow[:], wl)
		common := -hcbkt * (1 / single(heliumEdgesLow[0]))
		for i := first; i < len(heliumEdgesLow); i++ {
			thermal := math.Exp(common+hcbkt*(1/single(heliumEdgesLow[i]))) * single(heliumWeights[i])
			metastable += float64(heliumLowCrossSection(wl, i) * thermal)
		}
	}
	threshold := hcbkt / single(504.3)
	common := -hcbkt * (1 / single(heliumEdgesLow[0]))
	start, _ := edgeIndex(heliumEdgesHigh[2:9], wl)
	sum := 0.0
	for j := start + 2; j < 9; j++ {
		level := float64(j + 1)
		population := math.Exp(common+hcbkt*(1/single(heliumEdgesHigh[j]))) / ((level * level) * level)
		sum += float64(population * single(heliumCrossSections[j]))
	}
	last := math.Exp(common+hcbkt*(1/single(heliumEdgesHigh[9]))) / 1000
	b := sum + (single(1807.240)*last-single(.8072399)*math.Exp(-threshold))/(2*threshold)
	return float64(single(.9717088e-12)*thetaCube)*b*stimulatedCube + float64(metastable*stimulated)
}

func heliumLowCrossSection(wl float64, i int) float64 {
	l := math.Log(wl)
	if i < 3 {
		c := [3][6]float32{
			{-2.850692e-2, .2080816, 2.549101, -14.97997, 0, 0},
			{-7.056869e-3, .1809394, -1.828635, 8.900841, -17.78231, -7.89472e-2},
			{3.591294e-3, -.1959804, 4.233733, -20.84862, 0, 0},
		}[i]
		power := 1.0
		if i == 1 {
			power = l
		}
		exponent := ((((single(c[0])*l+single(c[1]))*l+single(c[2]))*l+single(c[3]))*power+single(c[4]))*power + single(c[5])
		return math.Exp(exponent) * single(1e-18)
	}
	j := i - 3
	exponent := [...]float32{-68.88230, -71.45087}
	coefficient := [...]float32{3.3, 3.6}
	offset := math.Exp(single(exponent[j]) + float64(single(coefficient[j])*l))
	edge := single(heliumEdgesLow[i])
	if math.Abs(wl-edge) <= .5 {
		atEdge := [...]float32{.3099204e-21, .22849203e-21}
		return single(atEdge[j])/wl + offset
	}
	k := single(1.097224e-3) * edge * wl / (edge - wl)
	root := math.Sqrt(k)
	cuk, sniv, cote := [...]float32{.3025, .235225}, [...]float32{.55, .485}, [...]float32{3.136954e-23, 8.195952e-24}
	u := 1 + float64(single(cuk[j])*k)
	return single(cote[j])/(wl*(1-math.Exp(-single(6.283185)*root)))*
		math.Pow(k/u, 6)*((1+k)/u)*((4+k)/u)*math.Exp(-4*root*math.Atan(1/(single(sniv[j])*root))) + offset
}
