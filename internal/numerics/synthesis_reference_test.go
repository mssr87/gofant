package numerics

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestPFANTSynthesisNumericsReference(t *testing.T) {
	var fixture struct {
		UpstreamCommit string `json:"upstream_commit"`
		Resampling     []struct {
			Name                string
			Hydrogen            bool
			X, Y, Targets, Want []referenceFloat
			First, Last         int
		}
		Flux []struct {
			Name                    string
			DiskPosition            bool `json:"disk_position"`
			Quadrature              int
			Mu, Want                referenceFloat
			Column, Opacity, Source []referenceFloat
			HydrogenDepth           []referenceFloat `json:"hydrogen_depth"`
		}
		Voigt []struct {
			Name                         string
			Damping, Offset, Width, Want referenceFloat
		}
	}
	data, err := os.ReadFile("testdata/pfant-synthesis.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	const revision = "49f397fa38a3e2917e4167a387bb716bd089638d"
	if fixture.UpstreamCommit != revision || len(fixture.Resampling) == 0 || len(fixture.Flux) == 0 || len(fixture.Voigt) == 0 {
		t.Fatal("expected pinned PFANT resampling, flux and Voigt cases")
	}
	for _, tc := range fixture.Resampling {
		t.Run(tc.Name, func(t *testing.T) {
			x, y, targets := referenceVector(tc.X), referenceVector(tc.Y), referenceVector(tc.Targets)
			got := make([]float64, len(targets))
			if tc.Hydrogen {
				start, end, err := ResampleHydrogenDepth(got, x, y, targets)
				if err != nil {
					t.Fatal(err)
				}
				if start != tc.First-1 || end != tc.Last-1 {
					t.Fatalf("hydrogen bounds [%d, %d), Fortran translated to [%d, %d)",
						start, end, tc.First-1, tc.Last-1)
				}
			} else if err := ResampleLinear(got, x, y, targets); err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.Want) {
				t.Fatalf("got %d samples, want %d", len(got), len(tc.Want))
			}
			for i, want := range tc.Want {
				if math.Float64bits(got[i]) != uint64(want) {
					t.Errorf("sample %d = %.17g (%016x), Fortran = %.17g (%016x)",
						i, got[i], math.Float64bits(got[i]), want.float64(), uint64(want))
				}
			}
		})
	}
	for _, tc := range fixture.Flux {
		t.Run(tc.Name, func(t *testing.T) {
			var hydrogen []float64
			if tc.HydrogenDepth != nil {
				hydrogen = referenceVector(tc.HydrogenDepth)
			}
			got, err := SynthesisFlux(make([]float64, len(tc.Column)+1), referenceVector(tc.Column), referenceVector(tc.Opacity),
				referenceVector(tc.Source), hydrogen, SynthesisFluxOptions{
					UseDiskPosition: tc.DiskPosition, Mu: tc.Mu.float64(), ExtendedQuadrature: tc.Quadrature == 1,
				})
			if err != nil {
				t.Fatal(err)
			}
			if math.Float64bits(got) != uint64(tc.Want) {
				t.Errorf("flux = %.17g (%016x), Fortran = %.17g (%016x)",
					got, math.Float64bits(got), tc.Want.float64(), uint64(tc.Want))
			}
		})
	}
	for _, tc := range fixture.Voigt {
		t.Run(tc.Name, func(t *testing.T) {
			got := Voigt(tc.Damping.float64(), tc.Offset.float64(), tc.Width.float64())
			want := tc.Want.float64()
			relative := math.Abs(got/want - 1)
			if math.IsNaN(relative) || relative > 1e-13 {
				t.Errorf("Voigt = %.17g, Fortran = %.17g (relative error %.3g)", got, want, relative)
			}
		})
	}
}
