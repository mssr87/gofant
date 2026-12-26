// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteSpectrumFilesPreservesBoundaryAndScale(t *testing.T) {
	makeBlock := func(waves []float64, norm []float64) SpectrumBlock {
		block := SpectrumBlock{WavelengthsAngstrom: waves, Normalized: norm}
		for _, value := range norm {
			block.Continuum = append(block.Continuum, 2e-5)
			block.Flux = append(block.Flux, 2e-5*value)
		}
		return block
	}
	blocks := []SpectrumBlock{
		makeBlock([]float64{6559, 6560}, []float64{.9, .8}),
		makeBlock([]float64{6560, 6561}, []float64{.3, .7}),
	}
	header := SpectrumFileHeader{Title: "Sun", TemperatureK: 5040, LogGravityCGS: 4.44, HeliumAbundance: .085,
		StartAngstrom: 6559, EndAngstrom: 6561, StepAngstrom: 1, PlotScaleX: 1, PlotScaleY: 1, FWHMAngstrom: .1}
	var spec, cont, norm bytes.Buffer
	if err := WriteSpectrumFiles(SpectrumFileWriters{Line: &spec, Continuum: &cont, Normalized: &norm}, header, blocks); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		file string
		want [2]string
	}{
		{spec.String(), [2]string{"        1.80000        1.60000", "        0.60000        1.40000"}},
		{cont.String(), [2]string{"        2.00000        2.00000", "        2.00000        2.00000"}},
		{norm.String(), [2]string{"        0.90000        0.80000", "        0.30000        0.70000"}},
	} {
		rows := strings.Split(strings.TrimSuffix(test.file, "\n"), "\n")
		if len(rows) != 4 || len(rows[0]) != 210 || len(rows[2]) != 210 ||
			rows[0][:25] != "    2Sun                 " ||
			rows[0][120:140] != "    6559.0    6560.0" || rows[2][120:140] != "    6560.0    6561.0" ||
			rows[1] != test.want[0] || rows[3] != test.want[1] {
			t.Errorf("unexpected PFANT spectrum records: %q", rows)
		}
	}
	var streamSpec, streamCont, streamNorm bytes.Buffer
	writer, err := NewSpectrumFileWriter(SpectrumFileWriters{Line: &streamSpec, Continuum: &streamCont, Normalized: &streamNorm}, header, len(blocks))
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteBlock(blocks[0]); err != nil {
		t.Fatal(err)
	}
	if err := writer.Finish(); err == nil || streamSpec.Len() == 0 {
		t.Fatal("expected the first block to be written and the stream to be incomplete")
	}
	badBlock := blocks[1]
	badBlock.WavelengthsAngstrom = []float64{6560.5, 6561.5}
	written := streamSpec.Len()
	if err := writer.WriteBlock(badBlock); err == nil || streamSpec.Len() != written {
		t.Fatal("expected invalid seam to fail before writing")
	}
	if err := writer.WriteBlock(blocks[1]); err != nil {
		t.Fatal(err)
	}
	if err := writer.Finish(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(spec.Bytes(), streamSpec.Bytes()) || !bytes.Equal(cont.Bytes(), streamCont.Bytes()) ||
		!bytes.Equal(norm.Bytes(), streamNorm.Bytes()) {
		t.Fatal("streamed output differs from batched output")
	}
	if err := writer.WriteBlock(blocks[1]); err == nil {
		t.Fatal("expected surplus block to be rejected")
	}

	blocks[1].WavelengthsAngstrom[0] = 6560.5
	if err := WriteSpectrumFiles(SpectrumFileWriters{Line: &spec}, header, blocks); err == nil {
		t.Fatal("expected invalid block seam to fail")
	}
}
