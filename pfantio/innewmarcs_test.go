package pfantio

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestInnewmarcsReference(t *testing.T) {
	checkInnewmarcsReference(t, filepath.Join("testdata", "innewmarcs"),
		referenceCase{name: "exact"}, referenceCase{name: "off-grid"}, referenceCase{name: "outside", outside: true})
}

func TestInnewmarcsLocalReference(t *testing.T) {
	root := os.Getenv("GOFANT_LOCAL_REFERENCE")
	if root == "" {
		t.Skip("run reference/innewmarcs/check-local.sh for the local MARCS grid comparison")
	}
	checkInnewmarcsReference(t, root, referenceCase{name: "solar", ascii: true}, referenceCase{name: "off-grid", ascii: true})
}

func TestInnewmarcsBundledReference(t *testing.T) {
	root := os.Getenv("GOFANT_BUNDLED_REFERENCE")
	if root == "" {
		t.Skip("run reference/innewmarcs/check-bundled.sh for the bundled PFANT grid comparison")
	}
	checkInnewmarcsReference(t, root, referenceCase{name: "legacy-rounding"})
}

type referenceCase struct {
	name    string
	outside bool
	ascii   bool
}

func checkInnewmarcsReference(t *testing.T, root string, cases ...referenceCase) {
	t.Helper()
	grid, err := ReadModelGrid(bytes.NewReader(readFixture(t, filepath.Join(root, "grid.mod"))))
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := atmosphere.NewGrid(grid)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(root, tc.name)
			target := readReferenceTarget(t, filepath.Join(dir, "main.dat"))
			wantIndices := readReferenceIndices(t, filepath.Join(dir, "innewmarcs_explain.txt"))

			if tc.outside {
				status, err := strconv.Atoi(strings.TrimSpace(string(readFixture(t, filepath.Join(dir, "reject-status.txt")))))
				if err != nil || status == 0 {
					t.Fatalf("fixture must record a nonzero Fortran rejection status, got %d (%v)", status, err)
				}
				_, selection, err := prepared.Interpolate(target, atmosphere.Options{})
				if err == nil || !selection.Outside {
					t.Fatalf("expected rejected out-of-range target, got selection %+v and error %v", selection, err)
				}
			}
			model, selection, err := prepared.Interpolate(target, atmosphere.Options{AllowOutside: tc.outside})
			if err != nil {
				t.Fatal(err)
			}
			if selection.Outside != tc.outside {
				t.Errorf("outside = %t, want %t", selection.Outside, tc.outside)
			}
			if selection.Indices != wantIndices {
				t.Errorf("model indices = %v, Fortran after index conversion = %v", selection.Indices, wantIndices)
			}
			var got bytes.Buffer
			if err := WriteInnewmarcsExplanation(&got, selection, "../grid.mod", "modeles.mod"); err != nil {
				t.Fatal(err)
			}
			assertReferenceBytes(t, dir, "innewmarcs_explain.txt", got.Bytes())
			got.Reset()
			if err := WriteModel(&got, model); err != nil {
				t.Fatal(err)
			}
			assertReferenceBytes(t, dir, "modeles.mod", got.Bytes())
			if tc.ascii {
				got.Reset()
				if err := WriteModelASC(&got, model); err != nil {
					t.Fatal(err)
				}
				assertReferenceBytes(t, dir, "modeles.asc", got.Bytes())
			}
		})
	}
}

func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The reference main.dat files use constant microturbulence, so the target
// coordinates are on the fourth line in both cases.
func readReferenceTarget(t *testing.T, path string) atmosphere.Parameters {
	t.Helper()
	lines := strings.Split(string(readFixture(t, path)), "\n")
	if len(lines) < 4 {
		t.Fatalf("missing model parameters in %s", path)
	}
	var target atmosphere.Parameters
	if _, err := fmt.Sscan(lines[3], &target.TemperatureK, &target.LogGravityCGS, &target.FeH); err != nil {
		t.Fatalf("read target from %s: %v", path, err)
	}
	return target
}

func readReferenceIndices(t *testing.T, path string) [8]int {
	t.Helper()
	var indices [8]int
	_, value, ok := strings.Cut(string(readFixture(t, path)), "innewmarcs indexes: '")
	if !ok {
		t.Fatalf("missing model indices in %s", path)
	}
	value, _, ok = strings.Cut(value, "'")
	if !ok {
		t.Fatalf("unterminated model indices in %s", path)
	}
	fields := strings.Fields(value)
	if len(fields) != len(indices) {
		t.Fatalf("got %d model indices in %s, want %d", len(fields), path, len(indices))
	}
	for i, field := range fields {
		if _, err := fmt.Sscan(field, &indices[i]); err != nil || indices[i] < 1 {
			t.Fatalf("invalid Fortran model index %q in %s", field, path)
		}
		indices[i]--
	}
	return indices
}
