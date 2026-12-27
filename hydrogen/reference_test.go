package hydrogen

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/continuum"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/pfantio"
)

func TestHydrogenReference(t *testing.T) {
	root := os.Getenv("GOFANT_HYDRO2_REFERENCE")
	if root == "" {
		t.Skip("run reference/hydro2/check-solar.sh for the pinned comparison")
	}
	modelFile := openReference(t, filepath.Join(root, "modeles.mod"))
	models, err := pfantio.ReadModelGrid(modelFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].TemperatureK != 5777 {
		t.Fatal("expected the bundled solar model")
	}

	metalPoor, err := pfantio.ReadModelGrid(openReference(t, filepath.Join(root, "metal-poor.mod")))
	if err != nil {
		t.Fatal(err)
	}
	if len(metalPoor) != 1 || metalPoor[0].FeH != -2 || metalPoor[0].AlphaFe <= 0 {
		t.Fatal("expected an alpha-enhanced metal-poor model")
	}
	table, err := pfantio.ReadIonizationTable(openReference(t, filepath.Join(root, "absoru2.dat")))
	if err != nil {
		t.Fatal(err)
	}
	enhancedTable, err := pfantio.ReadIonizationTable(openReference(t, filepath.Join(root, "enhanced.dat")))
	if err != nil {
		t.Fatal(err)
	}
	solarDensity, err := equilibrium.NeutralHydrogen(models[0], table, equilibrium.PFANTAbundanceDivisor)
	if err != nil {
		t.Fatal(err)
	}
	metalPoorDensity, err := equilibrium.NeutralHydrogen(metalPoor[0], table, equilibrium.PFANTAbundanceDivisor)
	if err != nil {
		t.Fatal(err)
	}
	enhancedDensity, err := equilibrium.NeutralHydrogen(metalPoor[0], enhancedTable, equilibrium.PFANTAbundanceDivisor)
	if err != nil {
		t.Fatal(err)
	}
	alpha := Transition{LowerLevel: 2, UpperLevel: 3, CenterAngstrom: 6562.817, ExcitationEV: 10.199, C1: 2442.326}
	gamma := Transition{LowerLevel: 2, UpperLevel: 5, CenterAngstrom: 4340.475, ExcitationEV: 10.199, C1: 74.4776}
	options := ProfileOptions{MicroturbulenceKMS: []float64{1}}
	balmerLines := []Transition{alpha, gamma}
	solarProfiles, err := CalculateProfiles(models[0], table, balmerLines, options)
	if err != nil {
		t.Fatal(err)
	}
	config, err := pfantio.ReadHydrogenConfig(openReference(t, filepath.Join(root, "varying", "main.dat")))
	if err != nil {
		t.Fatal(err)
	}
	velocities, err := SampleMicroturbulence(models[0], config.MicroturbulenceLogTau, config.MicroturbulenceKMS, false)
	if err != nil {
		t.Fatal(err)
	}
	varying, err := CalculateProfiles(models[0], table, []Transition{alpha}, ProfileOptions{MicroturbulenceKMS: velocities})
	if err != nil {
		t.Fatal(err)
	}
	enhanced, err := CalculateProfiles(metalPoor[0], enhancedTable, balmerLines, options)
	if err != nil {
		t.Fatal(err)
	}
	options.Workers = 2
	parallel, err := CalculateProfiles(metalPoor[0], enhancedTable, balmerLines, options)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(enhanced, parallel) {
		t.Fatal("alpha-enhanced profiles differ by worker count")
	}

	readProfile := func(dir, name string) []byte {
		t.Helper()
		profile, err := os.ReadFile(filepath.Join(root, dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return profile
	}
	if !bytes.Equal(readProfile("enhanced-alpha", "thalpha"), readProfile("enhanced-batch", "thalpha")) {
		t.Fatal("expected the first Fortran batch profile to match a fresh calculation")
	}
	if bytes.Equal(readProfile("enhanced-gamma", "thgamma"), readProfile("enhanced-batch", "thgamma")) {
		t.Fatal("expected the second Fortran batch profile to differ after the in-place abundance update")
	}
	metalPoorProfiles, err := CalculateProfiles(metalPoor[0], table, []Transition{alpha}, options)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		dir, name string
		model     atmosphere.Model
		density   []float64
		profile   OpticalDepthProfile
		table     equilibrium.IonizationTable
	}{
		{"thalpha", "thalpha", models[0], solarDensity, solarProfiles[0], table},
		{"thgamma", "thgamma", models[0], solarDensity, solarProfiles[1], table},
		{"metal-poor", "thalpha", metalPoor[0], metalPoorDensity, metalPoorProfiles[0], table},
		{"varying", "thalpha", models[0], solarDensity, varying[0], table},
		{"enhanced-alpha", "thalpha", metalPoor[0], enhancedDensity, parallel[0], enhancedTable},
		{"enhanced-gamma", "thgamma", metalPoor[0], enhancedDensity, parallel[1], enhancedTable},
	}
	for _, test := range cases {
		t.Run(test.dir, func(t *testing.T) {
			dir := filepath.Join(root, test.dir)
			checkReferenceLine(t, dir, test.name, test.model, test.density, test.profile)
			checkReferenceFlux(t, dir, test.name, test.model, test.profile, test.table, FluxOptions{UseDiskPosition: true, Mu: 1})
		})
	}
	for _, mode := range []struct {
		name    string
		options BroadeningOptions
	}{
		{"doppler", BroadeningOptions{DisableResonance: true}},
		{"griem", BroadeningOptions{GriemImpact: true}},
		{"griem-doppler", BroadeningOptions{GriemImpact: true, DisableResonance: true}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			options.Broadening = mode.options
			profiles, err := CalculateProfiles(models[0], table, balmerLines, options)
			if err != nil {
				t.Fatal(err)
			}
			for i, name := range []string{"thalpha", "thgamma"} {
				checkWrittenProfile(t, filepath.Join(root, mode.name, name), models[0], profiles[i])
			}
		})
	}
	for _, name := range []string{"flux6", "flux26", "flux-angle", "quadratic-divisor", "balmer"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(root, name)
			config, err := pfantio.ReadHydrogenConfig(openReference(t, filepath.Join(dir, "main.dat")))
			if err != nil {
				t.Fatal(err)
			}
			rows, err := pfantio.ReadHydrogenMap(openReference(t, filepath.Join(dir, "hmap.dat")))
			rows = config.HydrogenLines(rows)
			if err != nil || len(rows) == 0 {
				t.Fatalf("expected selected hmap transitions: %v", err)
			}
			if len(config.MicroturbulenceLogTau) != 0 {
				config.MicroturbulenceKMS, err = SampleMicroturbulence(models[0], config.MicroturbulenceLogTau, config.MicroturbulenceKMS, true)
				if err != nil {
					t.Fatal(err)
				}
			}
			transitions := make([]Transition, len(rows))
			for i, row := range rows {
				transitions[i] = Transition{row.LowerLevel, row.UpperLevel, row.CenterAngstrom, row.ExcitationEV, row.C1}
			}
			fluxOptions := FluxOptions{ExtendedQuadrature: name == "flux26", UseDiskPosition: config.UseDiskPosition, Mu: config.Mu}
			profileOptions := ProfileOptions{MicroturbulenceKMS: config.MicroturbulenceKMS}
			if name == "quadratic-divisor" {
				profileOptions.AbundanceDivisor = 11.7
			}
			profiles, diagnostics, err := CalculateProfilesWithFlux(models[0], table, transitions,
				profileOptions, fluxOptions)
			if err != nil {
				t.Fatal(err)
			}
			for i, row := range rows {
				checkWrittenProfile(t, filepath.Join(dir, row.Filename), models[0], profiles[i])
				checkReferenceFluxResult(t, dir, row.Filename, profiles[i], diagnostics[i])
			}
		})
	}
}

func checkReferenceLine(t *testing.T, root, name string, model atmosphere.Model, computedDensity []float64, profile OpticalDepthProfile) {
	t.Helper()
	trace := bufio.NewReader(openReference(t, filepath.Join(root, name+".ameru.dat")))
	var layers, waves int
	var transition Transition
	var line BroadenedLine
	scanReference(t, trace, &layers, &waves, &transition.LowerLevel, &transition.UpperLevel)
	scanReference(t, trace, &transition.CenterAngstrom, &transition.ExcitationEV, &transition.C1)
	line.LowerLevel, line.CenterAngstrom, line.ExcitationEV = transition.LowerLevel, transition.CenterAngstrom, transition.ExcitationEV
	if waves != 46 || len(model.Layers) != layers {
		t.Fatalf("unexpected reference dimensions %d layers, %d wavelengths", layers, waves)
	}
	line.OffsetsAngstrom = readSamples(t, trace, waves)
	line.Absorption = readSamples(t, trace, layers*waves)
	want := readSamples(t, trace, layers*waves)
	result, err := IntegrateOpticalDepth(model, line)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Depth) != len(want) || len(result.WavelengthsAngstrom) != waves {
		t.Fatal("unexpected Go profile dimensions")
	}
	checkSamples(t, "depths with reference broadening", result.Depth, want, waves, 1e-21)

	starkTrace := bufio.NewReader(openReference(t, filepath.Join(root, name+".stark.dat")))
	broadened := make([]float64, layers*waves)
	inputs := make([]BroadeningLayer, layers)
	referenceStark, computedStark := make([]float64, layers*waves), make([]float64, layers*waves)
	referenceDensity := make([]float64, layers)
	referenceParameters, computedParameters := make([]float64, 2*layers), make([]float64, 2*layers)
	upper := float64(transition.UpperLevel)
	regimeDenominator := upper * upper
	kernel := newResonanceKernel()
	for i := 0; i < layers; i++ {
		var damping, width, velocityCMS float64
		scanReference(t, starkTrace, &damping, &width, &inputs[i].NeutralHydrogenPerCM3, &velocityCMS)
		referenceDensity[i] = inputs[i].NeutralHydrogenPerCM3
		inputs[i].MicroturbulenceKMS = velocityCMS / 1e5
		start, end := i*waves, (i+1)*waves
		stark := referenceStark[start:end]
		for j := range stark {
			scanReference(t, starkTrace, &stark[j])
		}
		prepared, err := prepareStark(line.OffsetsAngstrom, transition, model.Layers[i], inputs[i], regimeDenominator, false)
		if err != nil {
			t.Fatalf("prepare layer %d: %v", i, err)
		}
		referenceParameters[2*i], referenceParameters[2*i+1] = damping, width
		copy(computedStark[start:end], prepared.normalized[:])
		computedParameters[2*i], computedParameters[2*i+1] = prepared.damping, prepared.width
		regimeDenominator = 2 * prepared.width
		if err := kernel.convolveResonance(broadened[i*waves:(i+1)*waves], line.OffsetsAngstrom, stark, damping, width); err != nil {
			t.Fatalf("convolve layer %d: %v", i, err)
		}
	}
	checkSamples(t, "broadened coefficients from reference Stark input", broadened, line.Absorption, waves, 0)
	checkSamples(t, "damping and width parameters", computedParameters, referenceParameters, 2, 0)
	checkSamples(t, "normalized Stark coefficients", computedStark, referenceStark, waves, 0)
	checkSamples(t, "neutral hydrogen densities", computedDensity, referenceDensity, 1, 0)
	for i := range inputs {
		inputs[i].NeutralHydrogenPerCM3 = computedDensity[i]
	}
	goLine, err := BroadenLine(model, transition, inputs)
	if err != nil {
		t.Fatal(err)
	}
	for i, offset := range goLine.OffsetsAngstrom {
		if offset != line.OffsetsAngstrom[i] {
			t.Fatalf("wavelength offset %d = %g, Fortran %g", i, offset, line.OffsetsAngstrom[i])
		}
	}
	checkSamples(t, "Go broadened coefficients", goLine.Absorption, line.Absorption, waves, 0)
	checkSamples(t, "depths from CalculateProfiles", profile.Depth, want, waves, 1e-21)
	path := filepath.Join(root, name)
	checkPrintedProfile(t, path, profile)
	checkWrittenProfile(t, path, model, profile)
}

func checkReferenceFlux(t *testing.T, dir, name string, model atmosphere.Model, profile OpticalDepthProfile, table equilibrium.IonizationTable, options FluxOptions) {
	t.Helper()
	input := bufio.NewReader(openReference(t, filepath.Join(dir, name+".flux.dat")))
	opacity := readSamples(t, input, profile.Layers)
	populations, err := equilibrium.HydrogenPopulations(model, table, equilibrium.PFANTAbundanceDivisor)
	if err != nil {
		t.Fatal(err)
	}
	computed, err := continuum.Hydro2Opacity(model, populations, profile.WavelengthsAngstrom[0])
	if err != nil {
		t.Fatal(err)
	}
	checkSamples(t, "continuum opacity", computed, opacity, 1, 0)
	got, err := CalculateFlux(model, profile, computed, options)
	if err != nil {
		t.Fatal(err)
	}
	checkReferenceFluxResult(t, dir, name, profile, got)
}

func checkReferenceFluxResult(t *testing.T, dir, name string, profile OpticalDepthProfile, got FluxProfile) {
	t.Helper()
	input := bufio.NewReader(openReference(t, filepath.Join(dir, name+".flux.dat")))
	readSamples(t, input, profile.Layers) // Continuum coefficient, compared by checkReferenceFlux.
	depth := readSamples(t, input, profile.Layers)
	expectedContinuum := readSamples(t, input, 1)
	line := readSamples(t, input, len(profile.WavelengthsAngstrom))
	checkSamples(t, "continuum optical depths", got.ContinuumOpticalDepth, depth, 1, 1e-21)
	checkSamples(t, "continuum flux", []float64{got.Continuum}, expectedContinuum, 1, 0)
	checkSamples(t, "line flux", got.Line, line, len(line), 0)
}

func checkSamples(t *testing.T, name string, got, want []float64, waves int, absTolerance float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %d samples, want %d", name, len(got), len(want))
	}
	maxRelative := 0.0
	for i, actual := range got {
		diff := math.Abs(actual - want[i])
		if !finite(actual) || diff > max(absTolerance, math.Abs(want[i])*5e-12) {
			t.Fatalf("%s, layer %d, wavelength %d: Go %.17g, Fortran %.17g",
				name, i/waves, i%waves, actual, want[i])
		}
		if want[i] != 0 {
			maxRelative = max(maxRelative, diff/math.Abs(want[i]))
		}
	}
	t.Logf("Compared %d full-precision %s, largest relative difference %.3g", len(want), name, maxRelative)
}

func checkWrittenProfile(t *testing.T, path string, model atmosphere.Model, profile OpticalDepthProfile) {
	t.Helper()
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := pfantio.WriteHydrogenProfile(&got, model, profile.WavelengthsAngstrom, profile.Depth); err != nil {
		t.Fatal(err)
	}
	lines, wantLines := bytes.Split(got.Bytes(), []byte("\n")), bytes.Split(want, []byte("\n"))
	if len(lines) != len(wantLines) {
		t.Fatalf("wrote %d profile lines, want %d", len(lines), len(wantLines))
	}
	for i, line := range lines {
		if !bytes.Equal(line, wantLines[i]) {
			t.Fatalf("profile record %d:\nGo      %q\nFortran %q", i+1, line, wantLines[i])
		}
	}
	t.Logf("Go output is byte-identical to %s", filepath.Base(path))
}

func checkPrintedProfile(t *testing.T, path string, got OpticalDepthProfile) {
	t.Helper()
	reader := bufio.NewReader(openReference(t, path))
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	var layers int
	var unused [4]float64
	scanReference(t, reader, &layers, &unused[0], &unused[1], &unused[2], &unused[3])
	var waves int
	scanReference(t, reader, &waves)
	if layers != got.Layers || waves != len(got.WavelengthsAngstrom) {
		t.Fatalf("unexpected reference dimensions %d layers, %d wavelengths", layers, waves)
	}
	for i, wavelength := range readSamples(t, reader, waves) {
		if math.Abs(got.WavelengthsAngstrom[i]-wavelength) > 5e-4 {
			t.Fatalf("wavelength %d = %g, reference = %g", i, got.WavelengthsAngstrom[i], wavelength)
		}
	}
	for i, depth := range readSamples(t, reader, layers*waves) {
		if math.Abs(got.Depth[i]-depth) > math.Abs(depth)*5.1e-4 {
			t.Fatalf("depth %d = %g, reference = %g", i, got.Depth[i], depth)
		}
	}
}

func openReference(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func scanReference(t *testing.T, r io.Reader, values ...any) {
	t.Helper()
	if _, err := fmt.Fscan(r, values...); err != nil {
		t.Fatal(err)
	}
}

func readSamples(t *testing.T, r io.Reader, count int) []float64 {
	t.Helper()
	values := make([]float64, count)
	for i := range values {
		scanReference(t, r, &values[i])
	}
	return values
}
