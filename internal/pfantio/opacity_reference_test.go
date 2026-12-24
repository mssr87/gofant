package pfantio

import (
	"bytes"
	"fmt"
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
	dirs := []string{filepath.Join(root, "solar"), filepath.Join(root, "off-grid")}
	targets := make([]atmosphere.Parameters, 8)
	for i := range targets {
		targets[i] = readReferenceTarget(t, filepath.Join(dirs[i%len(dirs)], "main.dat"))
	}
	for _, workers := range []int{1, 2, 4, 8} {
		t.Run(fmt.Sprintf("workers-%d", workers), func(t *testing.T) {
			emitted := 0
			err := grid.InterpolateOpacityBatch(t.Context(), targets, atmosphere.OpacityBatchOptions{Workers: workers},
				moo.ReadOpacity, func(index int, result atmosphere.OpacityResult) error {
					if index != emitted {
						t.Fatalf("emitted target %d, want %d", index, emitted)
					}
					emitted++
					dir := dirs[index%len(dirs)]
					wantIndices := readReferenceIndices(t, filepath.Join(dir, "innewmarcs_explain.txt"))
					if result.Selection.Outside || result.Selection.Indices != wantIndices {
						t.Fatalf("selection = %+v, want indices %v and an in-range target", result.Selection, wantIndices)
					}
					var output bytes.Buffer
					if err := WriteModel(&output, result.Model); err != nil {
						return err
					}
					assertReferenceBytes(t, dir, "modeles.mod", output.Bytes())
					output.Reset()
					if err := WriteOpacity(&output, result.Model, result.Opacity); err != nil {
						return err
					}
					assertReferenceBytes(t, dir, "modeles.opa", output.Bytes())
					return nil
				})
			if err != nil {
				t.Fatal(err)
			}
			if emitted != len(targets) {
				t.Fatalf("emitted %d targets, want %d", emitted, len(targets))
			}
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
