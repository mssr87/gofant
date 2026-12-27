// SPDX-License-Identifier: GPL-3.0-or-later

package gofant_test

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mssr87/gofant"
	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/httpio"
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
	return benchmarkPFANTInputs(b, grid, inputDir)
}

func benchmarkPFANTInputs(b *testing.B, grid *pfantio.MOOGrid, inputDir string) (gofant.Inputs, gofant.RunOptions) {
	b.Helper()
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
	for _, span := range []synthesis.Interval{
		{StartAngstrom: 6550, EndAngstrom: 6570, StepAngstrom: .02},
		{StartAngstrom: 6400, EndAngstrom: 6650, StepAngstrom: .02},
	} {
		runs := benchmarkBatchRuns(options, span)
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
					err := inputs.RunBatch(b.Context(), runs, execution, func(int, gofant.Result) error { return nil })
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func benchmarkBatchRuns(options gofant.RunOptions, span synthesis.Interval) []gofant.RunOptions {
	targets := []atmosphere.Parameters{
		{TemperatureK: 5777, LogGravityCGS: 4.44, FeH: 0},
		{TemperatureK: 5625, LogGravityCGS: 2.75, FeH: -.25},
		{TemperatureK: 4275, LogGravityCGS: 1.55, FeH: -.54},
		{TemperatureK: 4700, LogGravityCGS: 3.25, FeH: -.35},
	}
	runs := make([]gofant.RunOptions, 16)
	for i := range runs {
		runs[i] = options
		runs[i].Target, runs[i].Span = targets[i%len(targets)], span
	}
	return runs
}

func BenchmarkRunRemoteOpacityBatch(b *testing.B) {
	url, indexURL, inputDir := os.Getenv("GOFANT_REMOTE_MOO_URL"), os.Getenv("GOFANT_REMOTE_MOO_INDEX_URL"), os.Getenv("GOFANT_PFANT_INPUT_DIR")
	if url == "" || indexURL == "" || inputDir == "" {
		b.Skip("set GOFANT_REMOTE_MOO_URL, GOFANT_REMOTE_MOO_INDEX_URL, and GOFANT_PFANT_INPUT_DIR")
	}

	var requests, payload atomic.Int64
	client := &http.Client{Timeout: 15 * time.Second, Transport: benchmarkRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		res, err := http.DefaultTransport.RoundTrip(req)
		if err == nil && res.ContentLength > 0 {
			payload.Add(res.ContentLength)
		}
		return res, err
	})}
	source, err := httpio.OpenRange(b.Context(), client, url)
	if err != nil {
		b.Fatal(err)
	}
	req, err := http.NewRequestWithContext(b.Context(), http.MethodGet, indexURL, nil)
	if err != nil {
		b.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		b.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b.Fatalf("header index GET returned %s", res.Status)
	}
	grid, err := pfantio.ReadMOOGridWithIndex(source, source.Size(), source.ETag(), res.Body)
	if err != nil {
		b.Fatal(err)
	}
	inputs, options := benchmarkPFANTInputs(b, grid, inputDir)

	for _, span := range []synthesis.Interval{
		{StartAngstrom: 6550, EndAngstrom: 6570, StepAngstrom: .02},
		{StartAngstrom: 6400, EndAngstrom: 6650, StepAngstrom: .02},
	} {
		runs := benchmarkBatchRuns(options, span)
		for _, cacheMiB := range []int64{0, 16} {
			name := fmt.Sprintf("%gA/%dMiBCache", span.EndAngstrom-span.StartAngstrom, cacheMiB)
			b.Run(name, func(b *testing.B) {
				startRequests, startPayload := requests.Load(), payload.Load()
				runInputs := inputs
				for b.Loop() {
					runInputs.LoadOpacity = grid.CachedOpacityLoader(cacheMiB << 20)
					err := runInputs.RunBatch(b.Context(), runs, gofant.BatchOptions{Workers: 4}, func(int, gofant.Result) error { return nil })
					if err != nil {
						b.Fatal(err)
					}
				}
				b.ReportMetric(float64(requests.Load()-startRequests)/float64(b.N), "requests/op")
				b.ReportMetric(float64(payload.Load()-startPayload)/float64(b.N), "HTTP-B/op")
			})
		}
	}
}

type benchmarkRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip benchmarkRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return roundTrip(req)
}
