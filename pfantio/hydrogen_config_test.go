package pfantio

import (
	"slices"
	"strings"
	"testing"
)

func TestReadHydrogenConfigAndSelectLines(t *testing.T) {
	const main = `Sun
F 0.02 1 1 0.1
901
3
-10, -3
5
0.5 2D0 2.375
5777 4.44 0 0.08 0
.TRUE. 0.5
0
0
flux
4810.1 4860.1 100
`
	config, err := ReadHydrogenConfig(strings.NewReader(main))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(config.MicroturbulenceLogTau, []float64{-10, -3, 5}) ||
		!slices.Equal(config.MicroturbulenceKMS, []float64{0.5, 2, 2.375}) ||
		!config.UseDiskPosition || config.Mu != 0.5 || config.LowerAngstrom != 4810 || config.UpperAngstrom != 4861 {
		t.Fatalf("unexpected config %+v", config)
	}
	rows, err := ReadHydrogenMap(strings.NewReader("  # Balmer lines\n\nthalpha 2 3 6562.817 10.199 2442.326\nthbeta 2 4 4861.342 10.199 249.628\n"))
	if err != nil {
		t.Fatal(err)
	}
	lines := config.HydrogenLines(rows)
	if len(lines) != 1 || lines[0].Filename != "thbeta" {
		t.Fatalf("unexpected selected transitions %+v", lines)
	}
}

func TestReadHydrogenMapSplitH58Filename(t *testing.T) {
	rows, err := ReadHydrogenMap(strings.NewReader("H5 8      5   8 37395.353   13.055     57548.203\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := HydrogenMapEntry{Filename: "H58", LowerLevel: 5, UpperLevel: 8, CenterAngstrom: 37395.353, ExcitationEV: 13.055, C1: 57548.203}
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
}
