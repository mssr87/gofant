// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestReadLegacySpectrumKeepsLaterSeam(t *testing.T) {
	header := SpectrumFileHeader{Title: "Sun\x00", TemperatureK: 5040, LogGravityCGS: 4.44,
		StartAngstrom: 6559, EndAngstrom: 6561, StepAngstrom: 1}
	first, err := spectrumHeader(header, []float64{6559, 6560}, 2)
	if err != nil {
		t.Fatal(err)
	}
	second, err := spectrumHeader(header, []float64{6560, 6561}, 2)
	if err != nil {
		t.Fatal(err)
	}
	input := append(bytes.Clone(first), []byte(".9\n.8\n")...)
	input = append(input, second...)
	input = append(input, []byte(".3D0, .7\n")...)
	got, err := ReadLegacySpectrum(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Sun" || got.Spectrum.StartAngstrom != 6559 || got.EndAngstrom != 6561 || got.Spectrum.StepAngstrom != 1 ||
		!slices.Equal(got.Spectrum.Values, []float64{.9, .3, .7}) {
		t.Fatalf("unexpected spectrum: %+v", got)
	}
	if _, err := ReadLegacySpectrum(bytes.NewReader(input[:len(input)-4])); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated values: got %v, want unexpected EOF", err)
	}
	if _, err := ReadLegacySpectrum(strings.NewReader("short header\n")); err == nil {
		t.Fatal("expected a short header to be rejected")
	}
}
