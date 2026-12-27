// SPDX-License-Identifier: GPL-3.0-or-later

package gofant_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/pfantio"
	"github.com/mssr87/gofant/synthesis"
)

func benchmarkPFANTRun(b *testing.B) (gofant.Inputs, gofant.RunOptions) {
	b.Helper()
	gridPath, inputDir := os.Getenv("GOFANT_LOCAL_MOO"), os.Getenv("GOFANT_PFANT_INPUT_DIR")
	if gridPath == "" || inputDir == "" {
		b.Skip("set GOFANT_LOCAL_MOO and GOFANT_PFANT_INPUT_DIR to benchmark with local PFANT datasets")
	}
	source, err := os.Open(gridPath)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { source.Close() })
	info, err := source.Stat()
	if err != nil {
		b.Fatal(err)
	}
	grid, err := pfantio.ReadMOOGrid(source, info.Size())
	if err != nil {
		b.Fatal(err)
	}
	inputs, options, err := gofant.ReadPFANTRun(gofant.PFANTRunFiles{
		Grid: grid.Grid(), LoadOpacity: grid.ReadOpacity,
		Open: func(name string) (io.ReadCloser, error) {
			return os.Open(filepath.Join(inputDir, name))
		},
	})
	if err != nil {
		b.Fatal(err)
	}

	options.Workers = 0
	options.HydrogenMetallicityDex = nil
	options.IntervalWidthAngstrom = 10
	options.Broadening = &gofant.Broadening{StepAngstrom: .04, FWHMAngstrom: .3}
	return inputs, options
}

func BenchmarkRunWideSpectrum(b *testing.B) {
	inputs, options := benchmarkPFANTRun(b)
	options.Target = atmosphere.Parameters{TemperatureK: 5777, LogGravityCGS: 4.44, FeH: 0}
	options.Span = synthesis.Interval{StartAngstrom: 6400, EndAngstrom: 6650, StepAngstrom: .02}
	for _, workers := range []int{1, 4, 8} {
		b.Run(fmt.Sprintf("%dWorkers", workers), func(b *testing.B) {
			run := options
			run.Workers = workers
			if _, err := inputs.Run(b.Context(), run); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := inputs.Run(b.Context(), run); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkRunBatch(b *testing.B) {
	inputs, options := benchmarkPFANTRun(b)
	targets := []atmosphere.Parameters{
		{TemperatureK: 5777, LogGravityCGS: 4.44, FeH: 0},
		{TemperatureK: 5625, LogGravityCGS: 2.75, FeH: -.25},
		{TemperatureK: 4275, LogGravityCGS: 1.55, FeH: -.54},
		{TemperatureK: 4700, LogGravityCGS: 3.25, FeH: -.35},
	}
	for _, span := range []synthesis.Interval{
		{StartAngstrom: 6550, EndAngstrom: 6570, StepAngstrom: .02},
		{StartAngstrom: 6400, EndAngstrom: 6650, StepAngstrom: .02},
	} {
		var runs [16]gofant.RunOptions
		for i := range runs {
			runs[i] = options
			runs[i].Target, runs[i].Span = targets[i%len(targets)], span
		}
		for _, execution := range []gofant.BatchOptions{
			{Workers: 1, ConcurrentTargets: 1},
			{Workers: 4, ConcurrentTargets: 1},
			{Workers: 4, ConcurrentTargets: 2},
			{Workers: 4, ConcurrentTargets: 4},
		} {
			name := fmt.Sprintf("%gA/%dWorkers/%dTargets", span.EndAngstrom-span.StartAngstrom, execution.Workers, execution.ConcurrentTargets)
			b.Run(name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					err := inputs.RunBatch(b.Context(), runs[:], execution, func(int, gofant.Result) error { return nil })
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
