// SPDX-License-Identifier: GPL-3.0-or-later

package gofant_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/synthesis"
)

const mainConfigFixture = `Test target
.T., 2D-2, 5.0, 1.0, 0.12 ! Sampling and broadening
901
3
-10, -3
5
0.5 2D0 2.375
5777 4.44 -0.4 0.08 0
.TRUE. 0.5
-0.6

flux
4810.1 4860.1 10.9
`

func TestReadPFANTRunOptions(t *testing.T) {
	got, err := gofant.ReadPFANTRunOptions(strings.NewReader(mainConfigFixture))
	if err != nil {
		t.Fatal(err)
	}
	hydrogenMetallicity := -.4
	want := gofant.RunOptions{
		Target:                 atmosphere.Parameters{TemperatureK: 5777, LogGravityCGS: 4.44, FeH: -.4},
		Span:                   synthesis.Interval{StartAngstrom: 4810, EndAngstrom: 4861, StepAngstrom: .02},
		IntervalWidthAngstrom:  10,
		Composition:            gofant.Composition{AbundanceOffsetDex: -.6},
		Flux:                   synthesis.FluxOptions{UseDiskPosition: true, Mu: .5},
		MicroturbulenceKMS:     []float64{.5, 2, 2.375},
		MicroturbulenceLogTau:  []float64{-10, -3, 5},
		HydrogenMetallicityDex: &hydrogenMetallicity,
		PFANTOutput:            gofant.PFANTOutputMetadata{FluxPrefix: "flux", PlotScaleX: 5, PlotScaleY: 1},
		Broadening:             &gofant.Broadening{FWHMAngstrom: .12},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestReadPFANTRunOptionsValidation(t *testing.T) {
	for _, tc := range []struct {
		name, old, replacement, message string
	}{
		{"step", "2D-2", "0", "invalid synthesis step"},
		{"fwhm", "0.12", "-1", "invalid broadening FWHM"},
		{"abundance offset", "-0.6", "invalid", "invalid number"},
		{"interval width", "10.9", "0.5", "invalid interval width"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := strings.Replace(mainConfigFixture, tc.old, tc.replacement, 1)
			_, err := gofant.ReadPFANTRunOptions(strings.NewReader(file))
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("got %v, want %q", err, tc.message)
			}
			// Hydro2 has no dependency on these synthesis settings.
			if _, err := pfantio.ReadHydrogenConfig(strings.NewReader(file)); err != nil {
				t.Fatalf("hydrogen config: %v", err)
			}
		})
	}

	file := strings.Replace(mainConfigFixture, "0.12", "0", 1)
	got, err := gofant.ReadPFANTRunOptions(strings.NewReader(file))
	if err != nil || got.Broadening != nil {
		t.Fatalf("zero FWHM set broadening to %+v, error %v", got.Broadening, err)
	}
}

func TestReadPFANTRunOptionsRepeatedValues(t *testing.T) {
	expanded := strings.NewReplacer(
		"5.0, 1.0", "1.0, 1.0",
		"0.5 2D0 2.375", "0.5 0.5 2.375",
	).Replace(mainConfigFixture)
	compact := strings.NewReplacer(
		"1.0, 1.0, 0.12", "\n! Continue sampling\n2*1.0, 0.12 /",
		"0.5 0.5 2.375", "2*0.5 2.375",
		"4810.1 4860.1 10.9", "4810.1 4860.1 1000000000*10.9 /",
	).Replace(expanded)
	want, err := gofant.ReadPFANTRunOptions(strings.NewReader(expanded))
	if err != nil {
		t.Fatal(err)
	}
	got, err := gofant.ReadPFANTRunOptions(strings.NewReader(compact))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("compact records produced different run options: %+v, %v", got, err)
	}
	hydrogen, err := pfantio.ReadHydrogenConfig(strings.NewReader(compact))
	if err != nil || !reflect.DeepEqual(hydrogen.MicroturbulenceKMS, got.MicroturbulenceKMS) {
		t.Fatalf("compact records produced different hydrogen settings: %+v, %v", hydrogen, err)
	}
	invalid := strings.Replace(compact, "2*0.5", "0*0.5", 1)
	if _, err := gofant.ReadPFANTRunOptions(strings.NewReader(invalid)); err == nil || !strings.Contains(err.Error(), "invalid repeated value") {
		t.Fatalf("zero repetition count should fail, got %v", err)
	}
}
