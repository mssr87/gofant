// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT's raiehu Griem branch and malt routine.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90

package hydrogen

import (
	"fmt"
	"math"

	"github.com/mssr87/gofant/internal/numerics"
)

const pfantPi = float64(float32(math.Pi))

type impactParameters struct {
	enabled, validInWing            bool
	transitionLimit, logLimitFactor float64
	ionTerm, gam1, gams, resonance  float64
}

func prepareImpact(a2, b2, lower, upper, regimeDenominator, centerSquared, temperature, electrons, electronSixth,
	field, cab, ionElectronLimit, logLimitRatio float64,
) impactParameters {
	cam := math.Pow(electrons, float64(float32(0.6666667)))
	cam2 := math.Pow(electrons, float64(float32(0.3333333)))
	b4 := b2 * b2
	g := float64(b4*upper) + float64((a2*a2)*lower)
	ho := math.Sqrt(b2 - a2)
	din := (b2 * a2) / ho
	dan := g / ((b2 * a2) * ho)
	rnt := float64(float32(4.6)) * math.Sqrt(1/temperature) *
		math.Log10(float64(float32(4e6))*temperature/(regimeDenominator*math.Sqrt(electrons))) * dan

	return impactParameters{
		enabled: regimeDenominator < float64(float32(1.39e4))/electronSixth ||
			regimeDenominator < float64(float32(1.277e5))*math.Sqrt(temperature)/cam2,
		validInWing:     b4 < float64(float32(2.1e10))*temperature/cam,
		transitionLimit: float64(float32(1.23e-18)) * centerSquared * regimeDenominator * cam,
		logLimitFactor:  logLimitRatio * float64(float32(2.305855)),
		ionTerm:         1 / math.Sqrt(ionElectronLimit),
		gam1:            float64(float32(1.217e-6)) * rnt * din * cam2,
		gams:            1.5 * pfantPi / math.Sqrt(ionElectronLimit/(field*cab)),
		resonance:       rnt,
	}
}

func (p impactParameters) evaluate(lower int, offset, alpha, beta, cab, ct, ionElectronLimit, ionLimit, screening float64,
	betaGrid []float64, table *[20]float64, loadTable func(float64, float64) error,
) (value, adjustedAlpha float64, err error) {
	wing := offset >= p.transitionLimit
	if offset > ionElectronLimit {
		return 2 * (ct / math.Pow(alpha, 2.5)), alpha / 0x1.965feap+0, nil
	}
	correction := 1.0
	if offset >= ionLimit {
		correction = math.Log(ionElectronLimit/offset) / p.logLimitFactor
	}
	if wing || beta >= 15 {
		factor, resonance := 1.0, p.resonance
		if offset >= ionLimit {
			resonance *= correction
		} else if !wing {
			factor = p.transitionLimit / offset
		}
		return (ct / math.Pow(alpha, 2.5)) * (1 + float64((p.ionTerm+resonance)*math.Sqrt(offset))) * factor, alpha, nil
	}
	gamma := p.gam1 + p.gams
	if lower != 3 && offset >= ionLimit {
		gamma = float64(p.gam1*correction) + p.gams
	}
	if gamma >= 10 {
		return (gamma / (pfantPi * (float64(beta*beta) + float64(gamma*gamma)))) / cab, alpha, nil
	}
	if err := loadTable(screening, offset); err != nil {
		return 0, 0, err
	}
	value, err = maltProfile(beta, gamma, betaGrid, table[:])
	return value / cab, alpha, err
}

// maltProfile integrates the impact kernel across the quasistatic table,
// using the same sections as PFANT. Outside these sections the pinned
// routine uses an uninitialized integration count.
func maltProfile(beta, gamma float64, grid, table []float64) (float64, error) {
	extent := beta + gamma
	if !finite(extent) || extent <= 0 || extent >= 20 || gamma <= 0 {
		return 0, fmt.Errorf("Griem impact integral outside PFANT's defined range at beta %g, gamma %g", beta, gamma)
	}
	n1, n2 := 30, 40
	switch {
	case extent >= 15:
		n1, n2 = 100, 10
	case extent >= 10:
		n1, n2 = 76, 20
	case extent >= 5:
		n1, n2 = 50, 30
	}
	h1, h2 := extent/float64(n1), (20-extent)/float64(n2)
	sample := func(x float64) float64 {
		delta := beta - x
		return numerics.QuadraticSample(grid, table, math.Abs(x)) * gamma / (float64(gamma*gamma) + float64(delta*delta))
	}
	integrate := func(n int, step float64, x *float64, sum float64) (float64, float64) {
		last := 0.0
		for i := 0; i < n; i += 2 {
			*x += step
			first := sample(*x)
			*x += step
			last = sample(*x)
			term := (float64(float64(float32(1.333333))*first) + float64(float64(float32(0.6666667))*last)) * math.Abs(step)
			sum = term + sum
		}
		return sum, last
	}
	x := 0.0
	positive, last := integrate(n1, h1, &x, 0)
	positive += float64(last*(h2-h1)) / 3
	positive, last = integrate(n2, h2, &x, positive)
	positive -= float64(last*h2) / 3
	x = 0
	negative, last := integrate(40, -0.5, &x, 0)
	negative -= last * 0.5 / 3

	wing := func(sign float64) float64 {
		bb := 2 * beta * sign
		aa := float64(beta*beta) + float64(gamma*gamma)
		q := math.Sqrt(aa)
		rm, en := math.Sqrt(2*q-bb), math.Sqrt(2*q+bb)
		aca := aa * aa
		rca := float64(float32(4.472136)) // sqrt(20.) in the source's binary32 precision.
		fac := (float64(bb*bb) - aa) / (aca * q)
		phi := bb/(4*aca*rm) - fac/(4*rm)
		return (3 * gamma / pfantPi) * ((-bb/aa+float64(float32(.1666667e-1)))/(aa*rca) +
			phi*math.Log((20+rca*rm+q)/(20-rca*rm+q)) + (fac/(2*en))*(pfantPi/2-math.Atan((20-q)/(rca*en))) +
			(bb/(2*aca*en))*(pfantPi-math.Atan((2*rca+rm)/en)-math.Atan((2*rca-rm)/en)))
	}
	body := (negative + positive + float64(sample(0)*(h1+0.5))/3) / pfantPi
	out := wing(1) + wing(-1) + body
	if !finite(out) {
		return 0, fmt.Errorf("non-finite Griem impact integral at beta %g, gamma %g", beta, gamma)
	}
	return out, nil
}
