// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/spectrum"
)

func TestNulbadReference(t *testing.T) {
	root := os.Getenv("GOFANT_PFANT_BASELINE")
	if root == "" {
		t.Skip("run reference/pfant/check-handoff.sh for the pinned nulbad reference")
	}
	dir := filepath.Join(root, "balmer-range")
	for _, tc := range []struct {
		name, input, output string
		step                float64
		convert             bool
	}{
		{"normalized", "flux.norm", "flux.norm.cv", .2, false},
		{"flux", "flux.spec", "flux.spec.cv", .2, false},
		{"continuum", "flux.cont", "flux.cont.cv", .2, false},
		{"unchanged_step", "flux.norm", "flux.norm.same.cv", 0, false},
		{"per_angstrom_flux", "flux.spec", "flux.spec.flam.cv", .2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input, err := os.Open(filepath.Join(dir, tc.input))
			if err != nil {
				t.Fatal(err)
			}
			defer input.Close()
			file, err := ReadLegacySpectrum(input)
			if err != nil {
				t.Fatal(err)
			}
			result, err := spectrum.Process(file.Spectrum, spectrum.Options{
				StepAngstrom: tc.step, FWHMAngstrom: .3, ConvertScaledFNuToFLambda: tc.convert,
			})
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := WriteNulbadSpectrum(&output, file, result); err != nil {
				t.Fatal(err)
			}
			reference, err := os.Open(filepath.Join(dir, tc.output))
			if err != nil {
				t.Fatal(err)
			}
			defer reference.Close()
			got, want := bufio.NewScanner(&output), bufio.NewScanner(reference)
			for i := range 2 {
				if !got.Scan() || !want.Scan() || got.Text() != want.Text() {
					t.Fatalf("header %d: got %q, PFANT %q", i+1, got.Text(), want.Text())
				}
			}
			maxRelative := 0.0
			for i := range result.Values {
				var gx, gy, wx, wy float64
				if !got.Scan() || !want.Scan() {
					t.Fatalf("output ended at sample %d", i)
				}
				_, gotErr := fmt.Sscan(got.Text(), &gx, &gy)
				_, wantErr := fmt.Sscan(want.Text(), &wx, &wy)
				relative := math.Abs(gy-wy) / max(math.Abs(wy), 1e-300)
				if gotErr != nil || wantErr != nil || gx != wx || !finiteSpectrumNumber(relative) || relative > 3e-15 {
					t.Fatalf("sample %d: got %q, PFANT %q", i, got.Text(), want.Text())
				}
				maxRelative = max(maxRelative, relative)
			}
			if got.Scan() || want.Scan() || got.Err() != nil || want.Err() != nil {
				t.Fatal("unexpected data after the final sample")
			}
			t.Logf("%d wavelengths and both headers match exactly; maximum relative flux difference %.3g", len(result.Values), maxRelative)
		})
	}
}
