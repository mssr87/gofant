// SPDX-License-Identifier: GPL-3.0-or-later

package synthesis

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSolarMultiIntervalSpectrumReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_BASELINE")
	if root == "" {
		t.Skip("run reference/pfant/check-handoff.sh for the multi-interval reference")
	}
	model, opacity, ionization, options := loadSolarSpectrumInputs(t, root)
	dir := filepath.Join(root, "multi-interval")
	trace := bufio.NewReader(openReferenceAt(t, dir, "blocks.trace"))
	scan := func(dst ...any) {
		t.Helper()
		if _, err := fmt.Fscan(trace, dst...); err != nil {
			t.Fatal(err)
		}
	}

	span := Interval{StartAngstrom: 6558, EndAngstrom: 6569, StepAngstrom: .02}
	const width = 4.
	starts, ends := []float64{6558, 6562, 6566}, []float64{6562, 6566, 6569.02}
	var count int
	scan(&count)
	if count != len(starts) {
		t.Fatalf("reference returned %d intervals, want %d", count, len(starts))
	}
	type sample struct{ wave, cont, flux, norm float64 }
	var stitched []sample
	var blocks []Spectrum
	var joinDifferences []float64
	var maxRelative float64
	compare := func(block, index int, got, want sample) {
		t.Helper()
		for i, pair := range [][2]float64{{got.wave, want.wave}, {got.cont, want.cont}, {got.flux, want.flux}, {got.norm, want.norm}} {
			relative := math.Abs(pair[0]-pair[1]) / math.Abs(pair[1])
			// All wavelengths are positive, and distinct block origins can
			// round the same wavelength differently in binary64.
			if math.IsNaN(relative) || relative > 5e-12 {
				t.Fatalf("block %d sample %d column %d: got %.17g, want %.17g (relative error %.3g)",
					block+1, index, i, pair[0], pair[1], relative)
			}
			if i != 0 {
				maxRelative = max(maxRelative, relative)
			}
		}
	}
	var previousBoundary sample
	err := StreamSpectrumBlocks(context.Background(), model, opacity, ionization, span, width, options, BlockOptions{}, func(index, count int, block Spectrum) error {
		final := index+1 == count
		i := len(blocks)
		if i >= count || final != (i == count-1) {
			t.Fatalf("unexpected interval %d, final=%t", i+1, final)
		}
		var rawCount int
		var start, end float64
		scan(&rawCount, &start, &end)
		emitted := len(block.WavelengthsAngstrom)
		stop := emitted - 1
		if final {
			stop++
		}
		if start != starts[i] || end != ends[i] || rawCount != stop+1 {
			t.Fatalf("reference block %d bounds [%g,%g], %d samples, Go emitted %d", i+1, start, end, rawCount, emitted)
		}
		for j := 0; j < rawCount; j++ {
			var want sample
			scan(&want.wave, &want.cont, &want.flux, &want.norm)
			if j < emitted {
				compare(i, j, sample{block.WavelengthsAngstrom[j], block.Continuum[j], block.Flux[j], block.Normalized[j]}, want)
			}
			if j == 0 && i > 0 {
				if want.wave != previousBoundary.wave || want.norm >= previousBoundary.norm {
					t.Fatalf("expected distinct shared boundary values with stronger hydrogen absorption on the right: left %+v, right %+v", previousBoundary, want)
				}
				joinDifferences = append(joinDifferences, previousBoundary.norm-want.norm)
			}
			if j == emitted-1 {
				previousBoundary = want
			}
			if j < stop {
				stitched = append(stitched, want)
			}
		}
		blocks = append(blocks, block)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var extra string
	if _, err := fmt.Fscan(trace, &extra); !errors.Is(err, io.EOF) {
		t.Fatalf("unexpected trailing trace data %q, %v", extra, err)
	}
	if len(blocks) != count {
		t.Fatalf("got %d intervals, want %d", len(blocks), count)
	}
	checkPrintedSpectrumBlocks(t, dir, blocks)
	spectrum, err := CalculateSpectrumRange(model, opacity, ionization, span, width, options)
	if err != nil {
		t.Fatal(err)
	}
	if size := len(spectrum.WavelengthsAngstrom); size != 551 || size != len(stitched) {
		t.Fatalf("unexpected stitched spectrum count %d", size)
	}
	for i, wave := range spectrum.WavelengthsAngstrom {
		if want := span.StartAngstrom + float64(span.StepAngstrom*float64(i)); wave != want {
			t.Fatalf("non-uniform wavelength at sample %d: got %.17g, want %.17g", i, wave, want)
		}
		compare(0, i, sample{wave, spectrum.Continuum[i], spectrum.Flux[i], spectrum.Normalized[i]}, stitched[i])
	}
	t.Logf("%d blocks, %d unique wavelengths, right-edge normalized flux changes %v, max relative flux error %.3g",
		count, len(stitched), joinDifferences, maxRelative)
}

func checkPrintedSpectrumBlocks(t *testing.T, root string, blocks []Spectrum) {
	t.Helper()
	for _, output := range []struct {
		name  string
		data  func(Spectrum) []float64
		scale float64
	}{
		{"flux.cont", func(s Spectrum) []float64 { return s.Continuum }, 1e5},
		{"flux.spec", func(s Spectrum) []float64 { return s.Flux }, 1e5},
		{"flux.norm", func(s Spectrum) []float64 { return s.Normalized }, 1},
	} {
		printed := bufio.NewScanner(openReferenceAt(t, root, output.name))
		for i, block := range blocks {
			if !printed.Scan() || len(printed.Text()) < 150 {
				t.Fatalf("%s block %d missing header: %v", output.name, i+1, printed.Err())
			}
			header := printed.Text()
			count, errCount := strconv.Atoi(strings.TrimSpace(header[:5]))
			samples, errSamples := strconv.Atoi(strings.TrimSpace(header[140:150]))
			values := output.data(block)
			if errCount != nil || errSamples != nil || count != len(blocks) || samples != len(values) {
				t.Fatalf("%s block %d unexpected header: %q", output.name, i+1, header)
			}
			if !printed.Scan() {
				t.Fatalf("%s block %d missing samples: %v", output.name, i+1, printed.Err())
			}
			want := strings.Fields(printed.Text())
			if len(want) != len(values) {
				t.Fatalf("%s block %d has %d printed samples, want %d", output.name, i+1, len(want), len(values))
			}
			for j, value := range values {
				if got := fmt.Sprintf("%.5f", value*output.scale); got != want[j] {
					t.Fatalf("%s block %d sample %d: got %s, want %s", output.name, i+1, j, got, want[j])
				}
			}
		}
		if printed.Scan() || printed.Err() != nil {
			t.Fatalf("%s has unexpected trailing data: %v", output.name, printed.Err())
		}
	}
}
