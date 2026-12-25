// SPDX-License-Identifier: GPL-3.0-or-later
//
// Adapted from PFANT by the PFANT contributors.
// https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90

// Package atmosphere interpolates stellar atmosphere models.
package atmosphere

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/mssr87/gofant/internal/numerics"
)

// Parameters locates an atmosphere in the model grid. LogGravityCGS is
// log10 of surface gravity in cm/s². FeH is the log iron abundance relative
// to the Sun, [Fe/H].
type Parameters struct {
	TemperatureK  float64
	LogGravityCGS float64
	FeH           float64
}

// Layer holds the standard PFANT model values at one depth. Theta is
// 5040 divided by the layer temperature in kelvin. Pressures are in dyn/cm².
// LogTauRoss is the base-10 log of Rosseland optical depth, a measure of
// how much the material above the layer blocks radiation.
type Layer struct {
	// HydrogenColumn is PFANT's nh depth coordinate for integrating optical
	// depth. It measures a column, distinct from the local density per volume.
	HydrogenColumn   float64
	Theta            float64
	ElectronPressure float64
	GasPressure      float64
	LogTauRoss       float64
}

// Model is an atmosphere without a wavelength-dependent opacity table.
// AlphaFe is [alpha/Fe]. Layers run from the outermost layer inward.
type Model struct {
	Parameters
	AlphaFe         float64
	HeliumAbundance float64
	Title           string
	AbundanceTitle  string
	Layers          []Layer
}

// Options controls how targets beyond the grid are handled.
type Options struct {
	// AllowOutside uses the closest endpoint on each out-of-range axis.
	AllowOutside bool
}

// Selection records the source models in PFANT interpolation order, using
// zero-based indices into the input grid. Exact axis matches repeat indices.
type Selection struct {
	Indices [8]int
	Outside bool
}

// The upstream default-real literal is rounded before assignment to real*8.
const equalityTolerance = float64(float32(1e-5))

// Interpolate finds and blends models on a grid ordered by FeH, then
// TemperatureK, then LogGravityCGS. Each FeH value can have its own temperature
// grid, and each temperature group can have its own gravity grid.
// Selected models must share a sequence of increasing optical-depth
// coordinates after their outer layers are trimmed.
func Interpolate(grid []Model, target Parameters, options Options) (Model, Selection, error) {
	if err := validateGrid(grid); err != nil {
		return Model{}, Selection{}, err
	}
	return Grid{models: grid}.Interpolate(target, options)
}

// Grid owns a validated, read-only model grid for repeated interpolation.
// A Grid can be shared across goroutines.
type Grid struct {
	models []Model
}

// NewGrid copies the models and their layers. The models must be ordered as
// required by Interpolate. Selection indices refer to that input order.
// Callers may release the input slice after preparation. Keeping both the
// input slice and the Grid also keeps both sets of layer data in memory.
func NewGrid(models []Model) (Grid, error) {
	if err := validateGrid(models); err != nil {
		return Grid{}, err
	}
	owned := slices.Clone(models)
	for i := range owned {
		owned[i].Layers = slices.Clone(owned[i].Layers)
	}
	return Grid{models: owned}, nil
}

func validateGrid(grid []Model) error {
	if len(grid) == 0 {
		return fmt.Errorf("atmosphere grid is empty")
	}
	for i, model := range grid {
		if !finite(model.FeH) || !finite(model.TemperatureK) || !finite(model.LogGravityCGS) {
			return fmt.Errorf("grid model %d has a non-finite coordinate", i)
		}
		if i > 0 && before(model.Parameters, grid[i-1].Parameters) {
			return fmt.Errorf("grid falls out of FeH, temperature, gravity order at model %d", i)
		}
	}
	return nil
}

// Interpolate finds and blends models without revalidating the grid coordinates.
func (g Grid) Interpolate(target Parameters, options Options) (Model, Selection, error) {
	model, selection, _, err := g.interpolate(target, options)
	return model, selection, err
}

func (g Grid) interpolate(target Parameters, options Options) (Model, Selection, interpolationPlan, error) {
	var selection Selection
	grid := g.models
	if len(grid) == 0 {
		return Model{}, selection, interpolationPlan{}, fmt.Errorf("atmosphere grid is empty")
	}
	metals, err := selectAxis(grid, 0, target.FeH, metallicity, options, &selection)
	if err != nil {
		return Model{}, selection, interpolationPlan{}, err
	}
	for z, metal := range metals {
		temps, err := selectAxis(grid[metal.start:metal.end], metal.start, target.TemperatureK, temperature, options, &selection)
		if err != nil {
			return Model{}, selection, interpolationPlan{}, err
		}
		for y, temp := range temps {
			gravities, err := selectAxis(grid[temp.start:temp.end], temp.start, target.LogGravityCGS, gravity, options, &selection)
			if err != nil {
				return Model{}, selection, interpolationPlan{}, err
			}
			i := 4*z + 2*y
			selection.Indices[i] = gravities[0].start
			selection.Indices[i+1] = gravities[1].start
		}
	}
	plan, err := planInterpolation(grid, target, selection.Indices)
	if err != nil {
		return Model{}, selection, interpolationPlan{}, err
	}
	model, err := plan.interpolateLayers(grid, target)
	return model, selection, plan, err
}

type axis uint8

const (
	metallicity axis = iota
	temperature
	gravity
)

func (a axis) coordinate(p Parameters) float64 {
	switch a {
	case metallicity:
		return p.FeH
	case temperature:
		return p.TemperatureK
	default:
		return p.LogGravityCGS
	}
}

func before(a, b Parameters) bool {
	if a.FeH != b.FeH {
		return a.FeH < b.FeH
	}
	if a.TemperatureK != b.TemperatureK {
		return a.TemperatureK < b.TemperatureK
	}
	return a.LogGravityCGS < b.LogGravityCGS
}

type group struct{ start, end int }

func selectAxis(models []Model, offset int, x float64, a axis, options Options, selection *Selection) ([2]group, error) {
	name := [...]string{"[Fe/H]", "temperature (K)", "log gravity (cgs)"}[a]
	if !finite(x) {
		return [2]group{}, fmt.Errorf("%s target must be finite, got %g", name, x)
	}
	at := func(i int) float64 { return a.coordinate(models[i].Parameters) }
	lower, upper, outside := numerics.BracketSorted(len(models), at, x, equalityTolerance)
	selection.Outside = selection.Outside || outside
	if outside && !options.AllowOutside {
		return [2]group{}, fmt.Errorf("%s %g is outside [%g, %g]", name, x, at(0), at(len(models)-1))
	}

	// Metallicity and temperature select whole groups. Gravity selects
	// individual records, including duplicates, as in PFANT.
	if a == gravity {
		return [2]group{{offset + lower, offset + lower + 1}, {offset + upper, offset + upper + 1}}, nil
	}
	span := func(i int) group {
		value := at(i)
		start := sort.Search(len(models), func(j int) bool { return at(j) >= value })
		end := sort.Search(len(models), func(j int) bool { return at(j) > value })
		return group{offset + start, offset + end}
	}
	first := span(lower)
	if lower == upper {
		return [2]group{first, first}, nil
	}
	return [2]group{first, span(upper)}, nil
}

const layerWidth = 5

type blendStep struct {
	left, right int
	weight      float64
}

type interpolationPlan struct {
	indices [8]int
	starts  [8]int
	count   int
	steps   [7]blendStep
}

func planInterpolation(grid []Model, target Parameters, indices [8]int) (interpolationPlan, error) {
	commonStart := math.Inf(-1)
	for _, i := range indices {
		layers := grid[i].Layers
		if len(layers) == 0 || !finite(layers[0].LogTauRoss) {
			return interpolationPlan{}, fmt.Errorf("grid model %d has no finite starting optical depth", i)
		}
		commonStart = max(commonStart, layers[0].LogTauRoss)
	}

	plan := interpolationPlan{indices: indices, count: len(grid[indices[0]].Layers)}
	for i, index := range indices {
		layers := grid[index].Layers
		// Select the shared depth by coordinate so the layer spacing can vary.
		start := 0
		for start < len(layers) && !sameDepth(layers[start].LogTauRoss, commonStart) {
			start++
		}
		if start == len(layers) {
			return interpolationPlan{}, fmt.Errorf("grid model %d has no layer at the common starting log optical depth %g", index, commonStart)
		}
		plan.starts[i] = start
		plan.count = min(plan.count, len(layers)-start)
	}

	step := 0
	for stage, a := range [...]axis{gravity, temperature, metallicity} {
		stride := 1 << stage
		for i := 0; i < len(indices); i += 2 * stride {
			left := a.coordinate(grid[indices[i]].Parameters)
			right := a.coordinate(grid[indices[i+stride]].Parameters)
			weight := numerics.LinearWeight(left, right, a.coordinate(target), equalityTolerance)
			plan.steps[step] = blendStep{i, i + stride, weight}
			step++
		}
	}
	return plan, nil
}

func (plan interpolationPlan) blend(values [8][]float64) error {
	for _, step := range plan.steps {
		left := values[step.left]
		if err := numerics.BlendLinear(left, left, values[step.right], step.weight); err != nil {
			return err
		}
	}
	return nil
}

func (plan interpolationPlan) interpolateLayers(grid []Model, target Parameters) (Model, error) {
	count := plan.count
	reference := grid[plan.indices[0]].Layers[plan.starts[0]:]
	var values [8][]float64
	modelWidth := count * layerWidth
	scratch := make([]float64, len(values)*modelWidth)
	for i, index := range plan.indices {
		start := plan.starts[i]
		layers := grid[index].Layers[start : start+count]
		values[i] = scratch[i*modelWidth : (i+1)*modelWidth]
		for j, layer := range layers {
			if !(layer.HydrogenColumn > 0 && layer.ElectronPressure > 0 && layer.GasPressure > 0) ||
				!finite(layer.HydrogenColumn) || !finite(layer.ElectronPressure) || !finite(layer.GasPressure) ||
				!finite(layer.Theta) || !finite(layer.LogTauRoss) {
				return Model{}, fmt.Errorf("grid model %d has invalid layer values at aligned layer %d", index, j)
			}
			if j > 0 && layer.LogTauRoss <= layers[j-1].LogTauRoss {
				return Model{}, fmt.Errorf("grid model %d has non-increasing log optical depth at aligned layer %d", index, j)
			}
			wantDepth := reference[j].LogTauRoss
			if !sameDepth(layer.LogTauRoss, wantDepth) {
				return Model{}, fmt.Errorf("grid model %d has log optical depth %g at aligned layer %d, want %g", index, layer.LogTauRoss, j, wantDepth)
			}
			k := j * layerWidth
			values[i][k] = math.Log10(layer.HydrogenColumn)
			values[i][k+1] = layer.Theta
			values[i][k+2] = math.Log10(layer.ElectronPressure)
			values[i][k+3] = math.Log10(layer.GasPressure)
			values[i][k+4] = layer.LogTauRoss
		}
	}
	if err := plan.blend(values); err != nil {
		return Model{}, err
	}
	result := grid[plan.indices[0]]
	result.Parameters = target
	result.Layers = make([]Layer, count)
	for i := range result.Layers {
		k := i * layerWidth
		v := values[0]
		result.Layers[i] = Layer{
			HydrogenColumn:   math.Pow(10, v[k]),
			Theta:            v[k+1],
			ElectronPressure: math.Pow(10, v[k+2]),
			GasPressure:      math.Pow(10, v[k+3]),
			LogTauRoss:       v[k+4],
		}
	}
	return result, nil
}

func finite(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0)
}

// The bundled PFANT grid contains binary32 rounding residuals even near zero.
// Corresponding depths there differ by up to 3 * 2^-23. Keep a small
// absolute allowance as well as the scaled binary32 allowance.
func sameDepth(a, b float64) bool {
	if a == b {
		return finite(a)
	}
	if !finite(a) || !finite(b) {
		return false
	}
	scale := max(math.Abs(a), math.Abs(b))
	const (
		binary32Epsilon        = 0x1p-23
		depthRoundingAllowance = 4 * binary32Epsilon
	)
	return math.Abs(a-b) <= max(depthRoundingAllowance, scale*binary32Epsilon)
}
