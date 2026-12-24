package pfantio

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mssr87/gofant/atmosphere"
)

func TestInnewmarcsLocalOpacityReference(t *testing.T) {
	root := os.Getenv("GOFANT_LOCAL_OPACITY_REFERENCE")
	if root == "" {
		t.Skip("run reference/innewmarcs/check-local.sh for the local opacity comparison")
	}
	f, err := os.Open(os.Getenv("GOFANT_LOCAL_MOO"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	moo, err := ReadMOOGrid(f, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	grid, err := atmosphere.NewGrid(moo.Models)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"solar", "off-grid"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(root, name)
			target := readReferenceTarget(t, filepath.Join(dir, "main.dat"))
			wantIndices := readReferenceIndices(t, filepath.Join(dir, "innewmarcs_explain.txt"))
			model, opacity, selection, err := grid.InterpolateWithOpacity(target, atmosphere.Options{}, moo.ReadOpacity)
			if err != nil {
				t.Fatal(err)
			}
			if selection.Outside || selection.Indices != wantIndices {
				t.Fatalf("selection = %+v, want indices %v and an in-range target", selection, wantIndices)
			}
			var output bytes.Buffer
			if err := WriteModel(&output, model); err != nil {
				t.Fatal(err)
			}
			assertReferenceBytes(t, dir, "modeles.mod", output.Bytes())
			output.Reset()
			if err := WriteOpacity(&output, model, opacity); err != nil {
				t.Fatal(err)
			}
			assertReferenceBytes(t, dir, "modeles.opa", output.Bytes())
		})
	}
}

func assertReferenceBytes(t *testing.T, dir, name string, got []byte) {
	t.Helper()
	want := readFixture(t, filepath.Join(dir, name))
	if bytes.Equal(got, want) {
		return
	}
	for i := range min(len(got), len(want)) {
		if got[i] != want[i] {
			t.Fatalf("%s differs at byte %d: got %02x, Fortran %02x", name, i, got[i], want[i])
		}
	}
	t.Fatalf("%s length = %d, Fortran = %d", name, len(got), len(want))
}
