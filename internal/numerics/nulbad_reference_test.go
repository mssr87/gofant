// SPDX-License-Identifier: GPL-3.0-or-later

package numerics

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestPFANTNulbadNumericsReference(t *testing.T) {
	var fixture struct {
		UpstreamCommit string `json:"upstream_commit"`
		Resampling     []struct {
			Name                string
			X, Y, Targets, Want []referenceFloat
		}
		Convolution []struct {
			Name                   string
			FWHM, Step             referenceFloat
			Samples, Weights, Want []referenceFloat
		}
	}
	data, err := os.ReadFile("testdata/pfant-nulbad.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	const revision = "49f397fa38a3e2917e4167a387bb716bd089638d"
	if fixture.UpstreamCommit != revision || len(fixture.Resampling) == 0 || len(fixture.Convolution) == 0 {
		t.Fatal("expected resampling and convolution fixtures from pinned PFANT")
	}
	for _, tc := range fixture.Resampling {
		t.Run(tc.Name, func(t *testing.T) {
			got := make([]float64, len(tc.Targets))
			if err := ResampleQuadratic(got, referenceVector(tc.X), referenceVector(tc.Y), referenceVector(tc.Targets)); err != nil {
				t.Fatal(err)
			}
			checkNulbadBits(t, got, tc.Want)
		})
	}
	for _, tc := range fixture.Convolution {
		t.Run(tc.Name, func(t *testing.T) {
			kernel, err := GaussianKernel(tc.FWHM.float64(), tc.Step.float64())
			if err != nil {
				t.Fatal(err)
			}
			if len(kernel) != len(tc.Weights) {
				t.Fatalf("got %d kernel taps, want %d", len(kernel), len(tc.Weights))
			}
			for i, want := range tc.Weights {
				if delta := math.Abs(kernel[i]/want.float64() - 1); !finiteFloat(delta) || delta > 2e-15 {
					t.Errorf("weight %d = %.17g, PFANT = %.17g", i, kernel[i], want.float64())
				}
			}

			samples := referenceVector(tc.Samples)
			got := make([]float64, len(tc.Want))
			if err := ConvolveCenteredValid(got, samples, referenceVector(tc.Weights), 1); err != nil {
				t.Fatal(err)
			}
			checkNulbadBits(t, got, tc.Want)
			if err := ConvolveCenteredValid(got, samples, kernel, 1); err != nil {
				t.Fatal(err)
			}
			for i, want := range tc.Want {
				value := want.float64()
				if delta := math.Abs(got[i] - value); !finiteFloat(delta) || delta > 3e-15*max(1, math.Abs(value)) {
					t.Errorf("broadened sample %d = %.17g, PFANT = %.17g", i, got[i], value)
				}
			}
		})
	}
}

func checkNulbadBits(t *testing.T, got []float64, want []referenceFloat) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d samples, want %d", len(got), len(want))
	}
	for i, value := range got {
		if math.Float64bits(value) != uint64(want[i]) {
			t.Errorf("sample %d = %.17g (%016x), PFANT = %.17g (%016x)",
				i, value, math.Float64bits(value), want[i].float64(), uint64(want[i]))
		}
	}
}
