// SPDX-License-Identifier: GPL-3.0-or-later

package gofant_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/atomic"
	"github.com/mssr87/gofant/equilibrium"
	"github.com/mssr87/gofant/hydrogen"
	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/spectrum"
	"github.com/mssr87/gofant/synthesis"
)

func TestRunMatchesStageComposition(t *testing.T) {
	target := atmosphere.Parameters{TemperatureK: 4275, LogGravityCGS: 1.55, FeH: -.54}
	model := atmosphere.Model{Parameters: target, Title: "Test model", HeliumAbundance: .085, Layers: make([]atmosphere.Layer, 5)}
	opacity := atmosphere.Opacity{
		StandardWavelengthAngstrom: 5000,
		WavelengthsAngstrom:        []float64{6500, 6600},
		StandardOpacity:            make([]float64, 5),
		Absorption:                 make([]float64, 10),
		Scattering:                 make([]float64, 10),
		Abundances:                 [92]float64{12, 10.93},
	}
	for i := range model.Layers {
		model.Layers[i] = atmosphere.Layer{
			HydrogenColumn: float64(i+1) * 2e25, Theta: 1.2 - .1*float64(i),
			ElectronPressure: 1, GasPressure: float64(i + 1), LogTauRoss: float64(i) - 4,
		}
		opacity.Scattering[2*i], opacity.Scattering[2*i+1] = 1, 1
	}
	grid, err := atmosphere.NewGrid([]atmosphere.Model{model})
	if err != nil {
		t.Fatal(err)
	}
	line := hydrogen.Transition{LowerLevel: 2, UpperLevel: 3, CenterAngstrom: 6562.817, ExcitationEV: 10.199, C1: 2442.326}
	// The second transition is outside the window and has no line data.
	loads := 0
	inputs := gofant.Inputs{
		Grid: grid,
		LoadOpacity: func(index int) (atmosphere.Opacity, error) {
			if index != 0 {
				t.Fatalf("unexpected grid index %d", index)
			}
			loads++
			return opacity, nil
		},
		Ionization: equilibrium.IonizationTable{
			HeliumPerHydrogen: .085, MetalsPerHydrogen: .003,
			Metals: []equilibrium.Metal{{
				LogAbundance: 8.66, AtomicMass: 16, Ionization: []equilibrium.IonizationStage{{EnergyEV: 13.61}},
			}},
		},
		HydrogenLines: []hydrogen.Transition{line, {CenterAngstrom: 4340}},
		AtomicLines: []atomic.Transition{{
			Element: "FE", IonizationStage: 1, WavelengthAngstrom: 6559, ExcitationEV: 1, LogGF: -1, HydrogenBroadening: 1e-31,
		}},
		AtomicPartitions: map[string]atomic.PartitionTable{"FE": {
			AtomicMass: 56, IonizationEV: [2]float64{7.9, 16.2}, StartTheta: .5, StepTheta: .3,
			LogPartition: [3][]float64{{1, .9, .8, .7}, {1.1, 1, .9, .8}, {.3, .2, .1, 0}},
		}},
	}
	options := gofant.RunOptions{
		Target: target, Span: synthesis.Interval{StartAngstrom: 6556, EndAngstrom: 6572, StepAngstrom: .125},
		IntervalWidthAngstrom: 4, MicroturbulenceKMS: []float64{1},
		Composition: gofant.Composition{AbundancesPerHydrogen: map[string]float64{"FE": 1e-6}, AbundanceOffsetDex: .3},
		Broadening:  &gofant.Broadening{StepAngstrom: .25, FWHMAngstrom: .5},
	}
	got, err := inputs.Run(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	if got.Selection != (atmosphere.Selection{}) || loads != 1 {
		t.Fatalf("unexpected selection %+v or opacity load count %d", got.Selection, loads)
	}

	model, opacity, _, err = grid.InterpolateWithOpacity(target, atmosphere.Options{}, func(int) (atmosphere.Opacity, error) {
		return opacity, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := hydrogen.CalculateProfiles(model, inputs.Ionization, []hydrogen.Transition{line},
		hydrogen.ProfileOptions{MicroturbulenceKMS: options.MicroturbulenceKMS})
	if err != nil {
		t.Fatal(err)
	}
	stageOptions := synthesis.SpectrumOptions{
		HydrogenProfiles: profiles,
		Atomic: &synthesis.AtomicOptions{
			Transitions: inputs.AtomicLines, Partitions: inputs.AtomicPartitions,
			AbundancesPerHydrogen: map[string]float64{"FE": 1e-6 * math.Pow(10, .3)},
			MicroturbulenceKMS:    options.MicroturbulenceKMS,
		},
	}
	want, err := synthesis.CalculateSpectrumRange(model, opacity, inputs.Ionization, options.Span, options.IntervalWidthAngstrom, stageOptions)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Spectrum, want) {
		t.Fatal("pipeline spectrum differs from the stage calls")
	}
	if slices.Min(got.Spectrum.Normalized) >= 1 {
		t.Fatal("spectrum is missing absorption")
	}
	for _, column := range []struct {
		raw, broadened []float64
	}{
		{want.Flux, got.Broadened.Flux},
		{want.Continuum, got.Broadened.Continuum},
		{want.Normalized, got.Broadened.Normalized},
	} {
		processed, err := spectrum.Process(spectrum.Uniform{
			StartAngstrom: options.Span.StartAngstrom, StepAngstrom: options.Span.StepAngstrom, Values: column.raw,
		}, spectrum.Options{StepAngstrom: .25, FWHMAngstrom: .5})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(column.broadened, processed.Values) || !slices.Equal(got.Broadened.WavelengthsAngstrom, processed.WavelengthsAngstrom) {
			t.Fatal("pipeline broadening differs from processing each column directly")
		}
	}

	options.Workers = 4
	parallel, err := inputs.Run(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(parallel, got) {
		t.Fatal("worker count changed the result")
	}
	if options.Composition.AbundancesPerHydrogen["FE"] != 1e-6 {
		t.Fatal("run modified the input abundances")
	}

	t.Run("batch shares inputs and delivers in order", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			batchInputs := inputs
			batchInputs.LoadOpacity = func(int) (atmosphere.Opacity, error) { return opacity, nil }
			runs := []gofant.RunOptions{options, options, options}
			runs[0].Workers, runs[1].Workers, runs[2].Workers = 0, 1, 0
			runs[1].Span.StartAngstrom++
			runs[2].Span.EndAngstrom--
			var want []gofant.Result
			for _, run := range runs {
				result, err := batchInputs.Run(t.Context(), run)
				if err != nil {
					t.Fatal(err)
				}
				want = append(want, result)
			}

			secondStarted, thirdStarted := make(chan struct{}), make(chan struct{})
			runs[0].Progress = func(completed, _ int) error {
				if completed == 0 {
					<-secondStarted
				}
				return nil
			}
			runs[1].Progress = func(completed, _ int) error {
				if completed == 0 {
					close(secondStarted)
				}
				return nil
			}
			runs[2].Progress = func(completed, _ int) error {
				if completed == 0 {
					close(thirdStarted)
				}
				return nil
			}
			next := 0
			err := batchInputs.RunBatch(t.Context(), runs, gofant.BatchOptions{Workers: 5, ConcurrentTargets: 2},
				func(i int, got gofant.Result) error {
					if i != next || !reflect.DeepEqual(got, want[i]) {
						t.Errorf("unexpected result or delivery order for target %d", i)
					}
					next++
					if i == 0 {
						synctest.Wait()
						select {
						case <-thirdStarted:
							t.Error("third target started before a slot was released")
						default:
						}
					}
					return nil
				})
			if err != nil || next != len(runs) {
				t.Fatalf("batch delivered %d results, error %v", next, err)
			}

			stop := errors.New("stop collecting spectra")
			runs[0].Progress, runs[1].Progress, runs[2].Progress = nil, nil, nil
			err = batchInputs.RunBatch(t.Context(), runs, gofant.BatchOptions{Workers: 3}, func(i int, _ gofant.Result) error {
				if i != 0 {
					t.Errorf("delivered target %d after the callback failed", i)
				}
				return stop
			})
			if !errors.Is(err, stop) {
				t.Fatalf("got %v, want callback error", err)
			}

			runs[1].Workers = -1
			var emitted []int
			err = batchInputs.RunBatch(t.Context(), runs, gofant.BatchOptions{Workers: 3}, func(i int, _ gofant.Result) error {
				emitted = append(emitted, i)
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "target 1") || !slices.Equal(emitted, []int{0}) {
				t.Fatalf("got %v after delivering %v, want target 1 error after target 0", err, emitted)
			}
		})
	})

	t.Run("resume from prepared model and saved profiles", func(t *testing.T) {
		var modelFile, profileFile bytes.Buffer
		if err := pfantio.WriteModel(&modelFile, model); err != nil {
			t.Fatal(err)
		}
		if err := pfantio.WriteHydrogenProfile(&profileFile, model, profiles[0].WavelengthsAngstrom, profiles[0].Depth); err != nil {
			t.Fatal(err)
		}
		prepared, err := gofant.ReadPFANTPreparedAtmosphere(gofant.PFANTAtmosphereFiles{
			Model:       &modelFile,
			HydrogenMap: strings.NewReader("thalpha 2 3 6562.817 10.199 2442.326\nthgamma 2 5 4340.475 10.199 74.4776\n"),
			OpenHydrogenProfile: func(name string) (io.ReadCloser, error) {
				if name != "thalpha" {
					t.Fatalf("opened an out-of-range profile: %s", name)
				}
				return io.NopCloser(&profileFile), nil
			},
		}, options.Span)
		if err != nil {
			t.Fatal(err)
		}
		if len(prepared.HydrogenProfiles) != 1 {
			t.Fatalf("got %d saved profiles", len(prepared.HydrogenProfiles))
		}
		prepared.Opacity = opacity
		resumeInputs := inputs
		resumeInputs.Grid, resumeInputs.LoadOpacity = atmosphere.Grid{}, nil
		resumeInputs.HydrogenLines = []hydrogen.Transition{{CenterAngstrom: line.CenterAngstrom}}
		resume := options
		resume.Target, resume.Prepared = atmosphere.Parameters{}, prepared
		got, err := resumeInputs.Run(t.Context(), resume)
		if err != nil {
			t.Fatal(err)
		}
		stage := stageOptions
		stage.HydrogenProfiles = prepared.HydrogenProfiles
		want, err := synthesis.CalculateSpectrumRange(prepared.Model, opacity, inputs.Ionization, resume.Span, resume.IntervalWidthAngstrom, stage)
		if err != nil || !reflect.DeepEqual(got.Spectrum, want) {
			t.Fatalf("saved-input run differs from standalone synthesis: %v", err)
		}
		narrower := resume
		narrower.Span.StartAngstrom += 1
		if _, err := resumeInputs.Run(t.Context(), narrower); err != nil {
			t.Fatalf("narrowing the loaded span failed: %v", err)
		}
		wider := resume
		wider.Span.EndAngstrom += 1
		if _, err := resumeInputs.Run(t.Context(), wider); err == nil || !strings.Contains(err.Error(), "exceeds saved hydrogen profile coverage") {
			t.Fatalf("widening the loaded span should report incomplete coverage, got %v", err)
		}
		resume.PFANTOutput = gofant.PFANTOutputMetadata{PlotScaleX: 5, PlotScaleY: 1}
		var progress bytes.Buffer
		resume.Progress = func(completed, total int) error {
			return pfantio.WriteProgress(&progress, completed, total)
		}
		var output bytes.Buffer
		if err := resumeInputs.WritePFANTSpectrumFiles(t.Context(), resume, gofant.PFANTSpectrumOutput{
			Writers: pfantio.SpectrumFileWriters{Line: &output},
		}); err != nil {
			t.Fatal(err)
		}
		resume.Progress = nil
		var streamed bytes.Buffer
		var collected []float64
		var writer *pfantio.SpectrumFileWriter
		_, err = resumeInputs.StreamSpectrumBlocks(t.Context(), resume, func(block gofant.SpectrumBlock) error {
			if block.Index == 0 {
				var err error
				writer, err = pfantio.NewSpectrumFileWriter(pfantio.SpectrumFileWriters{Line: &streamed}, block.Header, block.Count)
				if err != nil {
					return err
				}
			}
			flux := block.Spectrum.Flux
			if block.Index+1 < block.Count {
				flux = flux[:len(flux)-1]
			}
			collected = append(collected, flux...)
			return writer.WriteBlock(pfantio.SpectrumBlock(block.Spectrum))
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := writer.Finish(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(output.Bytes(), streamed.Bytes()) || !slices.Equal(collected, got.Spectrum.Flux) {
			t.Fatal("one-pass streaming did not reproduce the legacy file and in-memory flux")
		}
		if want := "   0/   4\n   1/   4\n   2/   4\n   3/   4\n   4/   4\n"; progress.String() != want {
			t.Errorf("unexpected progress snapshots: %q", progress.String())
		}
		header, _, _ := strings.Cut(output.String(), "\n")
		if len(header) != 210 || strings.TrimSpace(header[165:180]) != "5.00000" || strings.TrimSpace(header[180:195]) != "1.00000" {
			t.Fatalf("saved-input spectrum did not use the imported plot scales: %q", header)
		}
		legacy, err := pfantio.ReadLegacySpectrum(&output)
		if err != nil || legacy.LogGravityCGS != 1.55 {
			t.Fatalf("saved-input spectrum did not use model gravity: %g, %v", legacy.LogGravityCGS, err)
		}
	})

	t.Run("quadratic microturbulence and hydrogen abundance divisor", func(t *testing.T) {
		custom := options
		custom.Broadening = nil
		custom.MicroturbulenceLogTau = []float64{-5, -2, 1}
		custom.MicroturbulenceKMS = []float64{.5, 1.5, 3}
		custom.QuadraticMicroturbulence = true
		custom.HydrogenAbundanceDivisor = 11.7
		metallicity := -1.7
		custom.HydrogenMetallicityDex = &metallicity
		velocities, err := hydrogen.SampleMicroturbulence(model, custom.MicroturbulenceLogTau, custom.MicroturbulenceKMS, true)
		if err != nil {
			t.Fatal(err)
		}
		hydrogenModel := model
		hydrogenModel.FeH = metallicity
		profiles, err := hydrogen.CalculateProfiles(hydrogenModel, inputs.Ionization, []hydrogen.Transition{line},
			hydrogen.ProfileOptions{MicroturbulenceKMS: velocities, AbundanceDivisor: 11.7})
		if err != nil {
			t.Fatal(err)
		}
		stage := stageOptions
		atomicStage := *stage.Atomic
		atomicStage.MicroturbulenceKMS = velocities
		stage.Atomic = &atomicStage
		stage.HydrogenProfiles = profiles
		want, err := synthesis.CalculateSpectrumRange(model, opacity, inputs.Ionization, custom.Span, custom.IntervalWidthAngstrom, stage)
		if err != nil {
			t.Fatal(err)
		}
		got, err := inputs.Run(t.Context(), custom)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Spectrum, want) {
			t.Fatal("pipeline did not match the nondefault hydrogen and atomic stage settings")
		}
	})

	t.Run("models-only grid", func(t *testing.T) {
		modelInputs, modelOptions := inputs, options
		modelInputs.LoadOpacity = nil
		modelOptions.Continuum.DisableMARCSScattering = true
		result, err := modelInputs.Run(t.Context(), modelOptions)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Equal(result.Spectrum.Continuum, got.Spectrum.Continuum) {
			t.Fatal("disabling MARCS scattering did not change the continuum")
		}
	})

	options.Broadening.FluxPerAngstrom = true
	t.Run("per angstrom", func(t *testing.T) {
		converted, err := inputs.Run(t.Context(), options)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(converted.Spectrum, got.Spectrum) || !converted.Broadened.FluxPerAngstrom ||
			!slices.Equal(converted.Broadened.Normalized, got.Broadened.Normalized) {
			t.Fatal("conversion changed the raw or normalized spectrum, or omitted units")
		}
		for _, column := range []struct {
			raw, broadened []float64
		}{
			{want.Flux, converted.Broadened.Flux},
			{want.Continuum, converted.Broadened.Continuum},
		} {
			scaled := make([]float64, len(column.raw))
			for i, value := range column.raw {
				scaled[i] = value * 1e5
			}
			reference, err := spectrum.Process(spectrum.Uniform{
				StartAngstrom: options.Span.StartAngstrom, StepAngstrom: options.Span.StepAngstrom, Values: scaled,
			}, spectrum.Options{StepAngstrom: .25, FWHMAngstrom: .5, ConvertScaledFNuToFLambda: true})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(converted.Broadened.WavelengthsAngstrom, reference.WavelengthsAngstrom) {
				t.Fatal("conversion changed the processed wavelength grid")
			}
			for i, value := range column.broadened {
				if relative := math.Abs(value/reference.Values[i] - 1); math.IsNaN(relative) || relative > 3e-15 {
					t.Fatalf("sample %d = %.17g, want %.17g", i, value, reference.Values[i])
				}
			}
		}
	})

	t.Run("stream legacy files", func(t *testing.T) {
		blocks, err := synthesis.CalculateSpectrumBlocks(model, opacity, inputs.Ionization, options.Span, options.IntervalWidthAngstrom, stageOptions)
		if err != nil {
			t.Fatal(err)
		}
		legacy := make([]pfantio.SpectrumBlock, len(blocks))
		for i, block := range blocks {
			legacy[i] = pfantio.SpectrumBlock(block)
		}
		header := pfantio.SpectrumFileHeader{
			Title: model.Title, TemperatureK: 4275, LogGravityCGS: 1.55, AbundanceOffsetDex: .3, HeliumAbundance: .085,
			StartAngstrom: 6556, EndAngstrom: 6572, StepAngstrom: .125, FWHMAngstrom: .5, PlotScaleX: 5, PlotScaleY: 1,
		}
		var expected, streamed [3]bytes.Buffer
		if err := pfantio.WriteSpectrumFiles(pfantio.SpectrumFileWriters{
			Line: &expected[0], Continuum: &expected[1], Normalized: &expected[2],
		}, header, legacy); err != nil {
			t.Fatal(err)
		}
		if err := inputs.WritePFANTSpectrumFiles(t.Context(), options, gofant.PFANTSpectrumOutput{
			Writers:    pfantio.SpectrumFileWriters{Line: &streamed[0], Continuum: &streamed[1], Normalized: &streamed[2]},
			PlotScaleX: 5, PlotScaleY: 1,
		}); err != nil {
			t.Fatal(err)
		}
		for i := range streamed {
			if !bytes.Equal(streamed[i].Bytes(), expected[i].Bytes()) {
				t.Errorf("streamed spectrum column %d differs from the buffered writer", i)
			}
		}
	})
}

func TestRunCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	inputs := gofant.Inputs{LoadOpacity: func(int) (atmosphere.Opacity, error) {
		t.Fatal("canceled run loaded opacity")
		return atmosphere.Opacity{}, nil
	}}
	_, err := inputs.Run(ctx, gofant.RunOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	err = inputs.RunBatch(ctx, []gofant.RunOptions{{}}, gofant.BatchOptions{}, func(int, gofant.Result) error {
		t.Fatal("canceled batch emitted a result")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("batch got %v, want context.Canceled", err)
	}
}
