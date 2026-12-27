// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/pfantio"
)

func TestArcturusContinuumModesReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_ARCTURUS")
	if root == "" {
		t.Skip("run reference/pfant/check-arcturus.sh for the continuum opacity reference")
	}
	input := os.Getenv("GOFANT_PFANT_GO_INPUT")
	if input == "" {
		input = root
	}
	config, err := pfantio.ReadMainConfig(openReferenceAt(t, root, "main.dat"))
	if err != nil {
		t.Fatal(err)
	}
	models, err := pfantio.ReadModelGrid(openReferenceAt(t, input, "modeles.mod"))
	if err != nil || len(models) != 1 {
		t.Fatalf("read reference model: got %d models, %v", len(models), err)
	}
	withOpacity, opacity, err := pfantio.ReadOpacity(openReferenceAt(t, input, "modeles.opa"), models[0])
	if err != nil {
		t.Fatal(err)
	}
	ionization, err := pfantio.ReadIonizationTable(openReferenceAt(t, root, "absoru2.dat"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                   string
		absorption, scattering bool
		calculated             bool
	}{
		{"default", false, true, true},
		{"calculated", false, false, true},
		{"absorption", true, false, false},
		{"scattering", false, true, false},
		{"tabulated", true, true, false},
		{"combined", true, true, true},
		{"calculated-absorption", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := SpectrumOptions{
				Flux: FluxOptions{UseDiskPosition: config.UseDiskPosition, Mu: config.Mu},
				Continuum: ContinuumOptions{
					IncludeMARCSAbsorption: tc.absorption, DisableMARCSScattering: !tc.scattering,
					DisableCalculatedOpacity: !tc.calculated,
				},
			}
			model, source := withOpacity, opacity
			if !opts.Continuum.UsesMARCS() {
				model, source = models[0], atmosphere.Opacity{}
			}
			span := Interval{StartAngstrom: config.LowerAngstrom, EndAngstrom: config.UpperAngstrom, StepAngstrom: config.StepAngstrom}
			if tc.name == "scattering" {
				span.StartAngstrom, span.EndAngstrom = 2000, 2002
			}
			blocks, err := CalculateSpectrumBlocks(model, source, ionization, span, config.IntervalWidthAngstrom, opts)
			if err != nil {
				t.Fatal(err)
			}
			header := pfantio.SpectrumFileHeader{
				Title: model.Title, TemperatureK: config.Parameters.TemperatureK, LogGravityCGS: config.Parameters.LogGravityCGS,
				AbundanceOffsetDex: config.AbundanceOffsetDex, HeliumAbundance: model.HeliumAbundance,
				StartAngstrom: span.StartAngstrom, EndAngstrom: span.EndAngstrom, StepAngstrom: span.StepAngstrom,
				PlotScaleX: 5, PlotScaleY: 1, FWHMAngstrom: config.FWHMAngstrom,
			}
			checkLegacySpectrumReference(t, filepath.Join(root, "continuum-modes", tc.name), blocks, header, "")
		})
	}
}
