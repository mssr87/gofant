package numerics

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"
)

// referenceFloat stores the IEEE 754 bits so fixtures preserve signed zero
// and can represent non-finite inputs without JSON number extensions.
type referenceFloat uint64

func (v *referenceFloat) UnmarshalJSON(data []byte) error {
	var hex string
	if err := json.Unmarshal(data, &hex); err != nil {
		return err
	}
	if len(hex) != 16 {
		return fmt.Errorf("expected 16 hex digits for binary64, got %q", hex)
	}
	bits, err := strconv.ParseUint(hex, 16, 64)
	if err != nil {
		return err
	}
	*v = referenceFloat(bits)
	return nil
}

func (v referenceFloat) float64() float64 {
	return math.Float64frombits(uint64(v))
}

func referenceVector(values []referenceFloat) []float64 {
	result := make([]float64, len(values))
	for i, v := range values {
		result[i] = v.float64()
	}
	return result
}

func TestPFANTReference(t *testing.T) {
	var fixture struct {
		UpstreamCommit string `json:"upstream_commit"`
		Tolerance      referenceFloat
		Weights        []struct {
			Name          string
			A, B, X, Want referenceFloat
		}
		Blends []struct {
			Name       string
			A, B, Want []referenceFloat
			Weight     referenceFloat
		}
		Brackets []struct {
			Name         string
			Grid         []referenceFloat
			X            referenceFloat
			Lower, Upper int
			Allow        bool
			Diagnostic   string
		}
	}
	data, err := os.ReadFile("testdata/pfant-numerics.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	const revision = "49f397fa38a3e2917e4167a387bb716bd089638d"
	if fixture.UpstreamCommit != revision {
		t.Fatalf("fixture commit = %s, want %s", fixture.UpstreamCommit, revision)
	}
	if len(fixture.Weights) == 0 || len(fixture.Blends) == 0 || len(fixture.Brackets) == 0 {
		t.Fatal("fixture must include cases for all three primitives")
	}
	tolerance := fixture.Tolerance.float64()
	// Fortran evaluates the original unsuffixed literal in its default real
	// kind and then widens it for K_EQ.
	if want := float64(float32(1e-5)); tolerance != want {
		t.Fatalf("fixture tolerance = %.17g, want %.17g", tolerance, want)
	}

	t.Run("LinearWeight", func(t *testing.T) {
		for _, tc := range fixture.Weights {
			t.Run(tc.Name, func(t *testing.T) {
				got := LinearWeight(tc.A.float64(), tc.B.float64(), tc.X.float64(), tolerance)
				if math.Float64bits(got) != uint64(tc.Want) {
					t.Errorf("weight = %.17g (%016X), Fortran = %.17g (%016X)",
						got, math.Float64bits(got), tc.Want.float64(), uint64(tc.Want))
				}
			})
		}
	})

	t.Run("BlendLinear", func(t *testing.T) {
		for _, tc := range fixture.Blends {
			t.Run(tc.Name, func(t *testing.T) {
				got := make([]float64, len(tc.Want))
				if err := BlendLinear(got, referenceVector(tc.A), referenceVector(tc.B), tc.Weight.float64()); err != nil {
					t.Fatal(err)
				}
				for i, want := range tc.Want {
					if math.Float64bits(got[i]) != uint64(want) {
						t.Errorf("sample %d = %.17g (%016X), Fortran = %.17g (%016X)",
							i, got[i], math.Float64bits(got[i]), want.float64(), uint64(want))
					}
				}
			})
		}
	})

	t.Run("Bracket", func(t *testing.T) {
		for _, tc := range fixture.Brackets {
			t.Run(tc.Name, func(t *testing.T) {
				lower, upper, outside, err := Bracket(referenceVector(tc.Grid), tc.X.float64(), tolerance)
				if err != nil {
					t.Fatal(err)
				}
				wantOutside := false
				switch tc.Diagnostic {
				case "none":
				case "warning":
					if !tc.Allow {
						t.Fatal("Fortran warned with out-of-range values disallowed")
					}
					wantOutside = true
				case "reject":
					if tc.Allow {
						t.Fatal("Fortran rejected a target with out-of-range values allowed")
					}
					wantOutside = true
				default:
					t.Fatalf("unknown Fortran diagnostic %q", tc.Diagnostic)
				}
				// The fixture keeps PFANT's one-based indices. The Go API
				// reports outside and leaves the warning or rejection to its caller.
				wantLower, wantUpper := tc.Lower-1, tc.Upper-1
				if lower != wantLower || upper != wantUpper || outside != wantOutside {
					t.Errorf("got (%d, %d, %t), Fortran after conversion = (%d, %d, %t)",
						lower, upper, outside, wantLower, wantUpper, wantOutside)
				}
			})
		}
	})
}
