// SPDX-License-Identifier: GPL-3.0-or-later

package spectrum

import (
	"math"
	"strconv"
	"testing"
)

func BenchmarkProcess(b *testing.B) {
	for _, tc := range []struct {
		name           string
		samples        int
		interval, fwhm float64
	}{
		{"250A_resampled", 12501, .04, .3},
		{"1000A_resampled", 50001, .04, .3},
		{"1000A_wide_kernel", 50001, .02, 2},
	} {
		workerLimits := []int{1}
		if tc.fwhm == 2 {
			workerLimits = append(workerLimits, 2, 4)
		}
		for _, workers := range workerLimits {
			b.Run(tc.name+"/workers="+strconv.Itoa(workers), func(b *testing.B) {
				input := Uniform{StartAngstrom: 4500, StepAngstrom: .02, Values: make([]float64, tc.samples)}
				for i := range input.Values {
					input.Values[i] = .9 + .1*math.Cos(float64(i)*.13)
				}
				options := Options{StepAngstrom: tc.interval, FWHMAngstrom: tc.fwhm, Workers: workers}
				b.ReportAllocs()
				for b.Loop() {
					if _, err := Process(input, options); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
