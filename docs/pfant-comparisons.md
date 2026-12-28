# GoFANT and pinned PFANT comparisons

These measurements compare GoFANT with PFANT commit
[`49f397fa38a3e2917e4167a387bb716bd089638d`](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d).
Compatibility checks and performance results use specific workloads.
See [PFANT compatibility decisions](pfant-compatibility.md) for
documented differences outside these measurements. The results below
cover several GoFANT revisions and workloads. The benchmark harnesses
run the current checkout, so use their results for measurements of a
specific release. The [legacy pipeline comparison](#nulbad-and-the-complete-pipeline)
includes file handoffs and broadening. The [SDK batch comparison](#in-memory-sdk-batch-scheduling)
uses in-memory handoffs and excludes catalog startup. The
[remote opacity cache comparison](#remote-opacity-cache) measures repeated
grid access over HTTP.

## Benchmark setup

The stage and raw-spectrum pipeline benchmarks use the 520-model MARCS
opacity grid and PFANT's bundled Arcturus composition and atmosphere settings. They use full
atomic and molecular catalogs, disk-integrated flux, H-alpha, and a
0.02 Å sample step. The 6550–6570 Å window uses three intervals of up to
8 Å. The 6500–6600 Å window uses ten 10 Å intervals. The grid is staged in
the container before timing.

Figures are medians of five warm runs in an ARM64 Linux container on an
Apple Silicon host. PFANT uses gfortran 12 with
`-O2 -ffp-contract=off`. GoFANT uses Go 1.27.5 and the public SDK.
Wall times include process startup, reading stage inputs, and writing
output files. Peak RSS is the maximum resident memory in a process.
For the sequential PFANT pipeline, it is the largest stage-process peak,
including its shell launcher. The timed runs use local files and omit
dataset downloads, compilation, and output comparison.

Run the benchmark from the repository root with the local
[MARCS opacity grid](usage.md#load-a-pfant-grid), Docker, and Go.

```sh
sh reference/pfant/benchmark/compare.sh /path/to/grid.moo
```

The harness emits raw CSV samples and checks the generated files byte for
byte. It uses the pinned reference image and all generated files stay in
temporary directories. [Benchmark harness](../reference/pfant/benchmark/compare.sh)

## `innewmarcs` · Atmosphere interpolation

This benchmark interpolates one off-grid Arcturus atmosphere and writes
`modeles.mod` and `modeles.opa`. Both files match byte for byte.

| Window (Å) | Engine | Workers | Wall time | Peak RSS | Speedup |
| --- | --- | ---: | ---: | ---: | ---: |
| 6550–6570 | PFANT | 1 | 92.8 ms | 505.4 MiB | — |
| 6550–6570 | GoFANT | 1 | 10.4 ms | 18.7 MiB | 8.88× |

GoFANT reads model headers and loads opacities for the selected models.
Both engines start the timed stage with the same local grid.
[Reference validation](../reference/innewmarcs/README.md#opacity-output)

An earlier end-to-end batch benchmark alternated 24 exact solar and
eight-model off-grid targets. Optimized PFANT took 1,889 ms and peaked
at 511 MiB. GoFANT prepared the grid once and took 159 ms at one worker
(27 MiB), 121 ms at four (39 MiB), and 122 ms at eight (71 MiB). Each
candidate wrote both files per target, and all output pairs matched.
[Batch benchmark and scope](progress/2026-12-23.md#bounded-parallel-opacity-batches)

## `hydro2` · Hydrogen line profiles

The stage starts with the serialized Arcturus atmosphere, reads the
H-alpha catalog entry, calculates the profile with flux diagnostics
enabled, and writes the H-alpha file. The two profile files match
byte for byte.

| Window (Å) | Engine | Workers | Wall time | Peak RSS | Speedup |
| --- | --- | ---: | ---: | ---: | ---: |
| 6550–6570 | PFANT | 1 | 55.7 ms | 6.0 MiB | — |
| 6550–6570 | GoFANT | 1 | 8.8 ms | 4.1 MiB | 6.34× |

The separate hydro2 reference harness covers all five documented
Balmer lines and additional broadening and atmosphere cases. The
12-profile Go worker-scaling benchmark measures an in-memory Go
workload and is reported separately.
[Profile reference validation](../reference/hydro2/README.md) · [Go worker scaling](progress/2026-12-24.md#hydrogen-profile-validation-and-concurrency)

## `pfant` · Spectral synthesis

The timed stage reads the prepared atmosphere, opacity, H-alpha profile,
and complete catalogs. It writes `flux.spec`, `flux.cont`, and
`flux.norm`. The output files match byte for byte, including the
samples at shared interval boundaries. These timings precede
[concurrent catalog loading](#concurrent-catalog-loading-and-shared-line-preparation).
In the measured parallel Go runs, the wavelength intervals use multiple workers.

| Window (Å) | Engine | Workers | Wall time | Peak RSS | Speedup |
| --- | --- | ---: | ---: | ---: | ---: |
| 6550–6570 | PFANT | 1 | 1.350 s | 396.5 MiB | — |
| 6550–6570 | GoFANT | 1 | 0.634 s | 110.6 MiB | 2.13× |
| 6550–6570 | GoFANT | 4 | 0.567 s | 99.0 MiB | 2.38× |
| 6500–6600 | PFANT | 1 | 2.060 s | 399.1 MiB | — |
| 6500–6600 | GoFANT | 1 | 0.963 s | 122.4 MiB | 2.14× |
| 6500–6600 | GoFANT | 4 | 0.653 s | 116.6 MiB | 3.15× |

The reference harness also covers solar and non-solar windows, raw flux
and line-opacity comparisons, and multiple Balmer lines.
[Synthesis reference validation](../reference/pfant/README.md)

### Continuum opacity modes

All three legacy flux files matched pinned PFANT byte for byte in the
seven nonempty combinations of calculated continuum opacity, MARCS
absorption, and MARCS scattering. Six combinations use 6059–6065 Å at
0.02 Å in the bundled Arcturus setup. The scattering-only case uses
2000–2002 Å because the same atmosphere is too optically thin for
PFANT's flux integration in the red window. The modes exclude line
absorption to isolate continuum behavior. The calculated-only case
uses the models-only handoff. [Reproduce the comparison](../reference/pfant/README.md#arcturus-synthesis)

### Automatic dissociation table

With `dissoc.dat` absent, the Arcturus reference run used the built-in
PFANT template filled from `abonds.dat`. GoFANT reproduced the
`auto-dissoc.dat` audit file byte for byte, including the solver controls
and molecular coefficients. Synthesis over 5155–5200 Å with the full atomic
and molecular catalogs matched all three legacy flux files byte for byte.
[Reproduce the comparison](../reference/pfant/README.md#arcturus-synthesis)

### Molecular catalog lists

The Arcturus 5155–5200 Å run also checks `mollist.dat` with two catalogs,
the shared molecular catalog followed by a separate MgH catalog. GoFANT
preserves that order. All three legacy spectra match pinned PFANT byte
for byte. [Reproduce the comparison](../reference/pfant/README.md#arcturus-synthesis)

### Atomic line-wing override

The pinned Arcturus 5155–5200 Å comparison uses an atomic wing radius
of 0.01 Å, below the normal catalog minimum. All three legacy spectrum
files matched byte for byte. [Reproduce the comparison](../reference/pfant/README.md#arcturus-synthesis)

## Pipeline · MARCS grid to spectrum

Both implementations open the grid and write the interpolated atmosphere,
opacity, hydrogen profile, and all three spectra. GoFANT uses one SDK
driver process and the same serialized handoffs used by the three PFANT
executables. Timing the entire workflow includes those handoffs and the
startup cost of each PFANT process. All six output files match byte for
byte. In these measurements, GoFANT's four-worker run parallelizes
spectral synthesis. The current harness also passes the limit to catalog
loading and hydrogen profile generation, which has one line in this setup.

| Window (Å) | Engine | Workers | Wall time | Peak RSS | Speedup |
| --- | --- | ---: | ---: | ---: | ---: |
| 6550–6570 | PFANT | 1 | 1.475 s | 505.4 MiB | — |
| 6550–6570 | GoFANT | 1 | 0.660 s | 112.2 MiB | 2.23× |
| 6550–6570 | GoFANT | 4 | 0.576 s | 110.2 MiB | 2.56× |
| 6500–6600 | PFANT | 1 | 2.268 s | 505.4 MiB | — |
| 6500–6600 | GoFANT | 1 | 1.012 s | 126.6 MiB | 2.24× |
| 6500–6600 | GoFANT | 4 | 0.678 s | 122.7 MiB | 3.34× |

The benchmark ends at the raw spectrum files. The reference harness
separately compares GoFANT's `nulbad` processing against PFANT on the
solar Balmer window.
[PFANT file handoff](../reference/pfant/README.md#multiple-balmer-lines-and-legacy-spectrum-output)

## End-to-end batch

This benchmark runs all three stages for **each of 16 targets**. The
batch repeats four atmosphere settings four times each. It uses the
solar composition tables for the two warmer settings and the Arcturus
tables for the two cooler settings. For each synthetic run configuration,
the synthesis abundance offset equals the atmosphere's metallicity in dex.

Each target starts from `grid.moo`, generates H-alpha, and synthesizes
6400–6650 Å at 0.02 Å spacing in 25 intervals. H-alpha lies inside this
window. The batch generates 96 files in total, including the intermediate
atmosphere, opacity, and hydrogen profile files for every target.

PFANT launches its three optimized executables for each target in
sequence. GoFANT uses one SDK driver process, prepares the grid and
parses the shared line catalogs once per batch, and uses the serialized
handoffs. The parallel runs apply the worker limit to atmosphere targets
and to synthesis intervals within each star. Each hydrogen call has one
line to calculate. Stars are synthesized sequentially, with parallelism
inside each star's wavelength span.

Run this benchmark with the same container and grid.

```sh
sh reference/pfant/benchmark/compare.sh --batch /path/to/grid.moo
```

Medians of three complete runs. All 96 files matched byte for byte
at every tested worker limit in every run.

| Engine | Worker limit | Pipeline time | Peak RSS | Speedup versus PFANT |
| --- | ---: | ---: | ---: | ---: |
| PFANT | 1 | 58.93 s | 509.3 MiB | — |
| GoFANT | 1 | 18.09 s | 151.7 MiB | 3.26× |
| GoFANT | 4 | 6.21 s | 170.2 MiB | 9.48× |
| GoFANT | 8 | 5.44 s | 185.4 MiB | 10.83× |

With 8 workers, GoFANT reduced the elapsed time by 91%
and peak RSS by 64% on this batch. The figures include all three
stages and the files written between them. `nulbad` is outside the
timed workflow.

## Worker scaling

Run the same harness with `--parallel` to measure one, two, four, and
eight GoFANT workers alongside serial PFANT.

```sh
sh reference/pfant/benchmark/compare.sh --parallel /path/to/grid.moo
```

The tests use the same compiler settings and warm-run methodology as
above. In this sweep, `GOMAXPROCS` was fixed at eight while the SDK worker
limit varied. The SDK caps workers at the number of available jobs.
Each worker count was checked byte for byte against PFANT before timing.

- **Atmosphere batch.** Sixteen targets repeat four configurations four
  times each. The configurations are exact solar, a 5625 K off-grid
  model, Arcturus, and a 4700 K off-grid model. GoFANT prepares the grid
  once per batch. PFANT runs once per target. Both write `modeles.mod`
  and `modeles.opa` for every target in input order.
- **Hydrogen profiles.** A single solar atmosphere with H-alpha through
  H-epsilon in the same run. Both engines read the atmosphere and line
  data, calculate the profiles with flux diagnostics, and write all five
  profile files.
- **Spectral synthesis.** The same prepared Arcturus inputs supply three
  windows with 3, 10, and 25 intervals. The 25-interval case covers
  6400–6650 Å in 10 Å blocks. Each run includes catalog loading and
  writes the three flux files.

### Median wall time

| Workload | PFANT serial | Go 1 | Go 2 | Go 4 | Go 8 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Atmosphere, 16 targets | 1.268 s | 0.137 s | 0.092 s | 0.090 s | 0.091 s |
| Hydrogen, 5 Balmer lines | 0.269 s | 0.034 s | 0.022 s | 0.015 s | 0.013 s |
| Synthesis, 20 Å | 1.338 s | 0.624 s | 0.580 s | 0.554 s | 0.551 s |
| Synthesis, 100 Å | 2.049 s | 0.925 s | 0.735 s | 0.654 s | 0.631 s |
| Synthesis, 250 Å | 3.461 s | 1.573 s | 1.080 s | 0.841 s | 0.769 s |

### Median peak RSS

| Workload | PFANT serial | Go 1 | Go 2 | Go 4 | Go 8 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Atmosphere, 16 targets | 509.3 MiB | 23.7 MiB | 35.8 MiB | 47.1 MiB | 83.0 MiB |
| Hydrogen, 5 Balmer lines | 6.0 MiB | 6.1 MiB | 6.2 MiB | 6.2 MiB | 6.2 MiB |
| Synthesis, 20 Å | 400.4 MiB | 100.2 MiB | 99.5 MiB | 108.2 MiB | 99.3 MiB |
| Synthesis, 100 Å | 398.5 MiB | 114.5 MiB | 123.1 MiB | 116.7 MiB | 124.8 MiB |
| Synthesis, 250 Å | 402.5 MiB | 123.9 MiB | 130.7 MiB | 130.4 MiB | 129.2 MiB |

### Speedup at the fastest measured worker limit

| Workload | Worker limit | Versus Go 1 | Versus pinned PFANT |
| --- | ---: | ---: | ---: |
| Atmosphere, 16 targets | 4 | 1.52× | 14.04× |
| Hydrogen, 5 Balmer lines | 8 | 2.53× | 20.16× |
| Synthesis, 20 Å | 8 | 1.13× | 2.43× |
| Synthesis, 100 Å | 8 | 1.47× | 3.25× |
| Synthesis, 250 Å | 8 | 2.05× | 4.50× |

For this atmosphere batch, two workers delivered most of the speedup.
Increasing the limit from four to eight raised peak RSS from 47.1 to
83.0 MiB for similar wall time. Hydrogen used at most five workers
because the run had five lines. The 20 Å synthesis run used at most
three workers. Catalog reads and output writing are included in the
synthesis timings, so the speedup grows as the spectrum calculation
takes a larger share of each run. These are stage benchmarks.

## Nulbad and the complete pipeline

The Arcturus benchmark covers 6400–6650 Å at 0.02 Å input spacing and
uses the three spectrum files from the same synthesis run. The standard
case resamples to 0.04 Å with a 0.3 Å Gaussian FWHM. The wide-kernel
case keeps 0.02 Å spacing and uses a 2 Å FWHM. Each standalone timing
reads and writes all three files. The complete pipeline also runs
atmosphere interpolation, H-alpha generation, and synthesis. The pinned
Fortran executables use `-O2 -ffp-contract=off` in the same ARM64 Linux
container as GoFANT.

| Workload | Pinned PFANT | GoFANT, 1 worker | GoFANT, 4 workers |
| --- | ---: | ---: | ---: |
| Nulbad, resampled | 57.6 ms | 7.3 ms | 7.5 ms |
| Nulbad, wide kernel | 79.9 ms | 18.7 ms | 13.7 ms |
| Complete pipeline, resampled | 3.845 s | 1.644 s | 0.871 s |

Standalone figures are medians of five runs. Pipeline figures are
medians of three. Full-pipeline peak RSS was 505 MiB for PFANT, 136 MiB
for serial GoFANT, and 145 MiB with four workers. In the wide-kernel
standalone case GoFANT used about 8 MiB and PFANT used about 5 MiB.
The harness checked the legacy headers and all parsed broadened
wavelengths and flux values. GoFANT uses one SDK driver process and
PFANT uses its separate executables, including one `nulbad` process
per spectrum file.

```sh
sh reference/pfant/benchmark/compare.sh --nulbad /path/to/grid.moo
```

### Mu Leo

The stock PFANT Mu Leo run spans 5650–5700 Å at 0.01 Å. Its atmosphere
metallicity, `[Fe/H] = +0.29`, exceeds the hosted MARCS grid's upper
endpoint. The pinned `innewmarcs` rejects the default run. With `--allow T`
in PFANT and `AllowOutside: true` in GoFANT, both use the grid endpoint
for the atmosphere and retain the stock synthesis abundance offset.

Using the legacy file handoff, `modeles.mod`, `modeles.opa`, `flux.spec`,
`flux.cont`, and `flux.norm` matched byte for byte. No hydrogen line
overlaps the stock wavelength window. After resampling to 0.02 Å with a
0.12 Å Gaussian FWHM, the headers and all 2,480 parsed wavelength and flux
values in each of the three broadened files matched exactly. The data
rows use different decimal formatting. The runnable SDK example uses
full-precision in-memory handoffs.
[Pinned Mu Leo inputs](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d/data/mu-leo) · [Runnable example](usage.md#run-a-hosted-example)

To isolate the per-angstrom conversion, both implementations started
from the same two legacy absolute flux files. GoFANT removed the file
scale before passing the values to the unscaled processing API. With
the same resampling and broadening settings, all 2,480 wavelengths
matched exactly against `nulbad --flam T`. The largest relative flux
differences were 5.03 × 10⁻¹⁶ for the line spectrum and 3.25 × 10⁻¹⁶
for the continuum.

### In-memory processing

On an Apple M2, medians of five Go runs showed the effect of removing
the temporary source-wavelength array from uniform resampling.

| Resampled window | Previous serial | Updated serial | Bytes allocated per operation |
| --- | ---: | ---: | ---: |
| 250 Å | 118 µs | 94 µs | 278,752 → 172,256 |
| 1000 Å | 460 µs | 372 µs | 1,016,033 → 614,624 |

A 1000 Å in-memory window with a 2 Å kernel at 0.02 Å spacing took
13.15 ms with one worker, 6.87 ms with two, and 3.66 ms with four.
Convolution accounted for 88% of sampled CPU time in the original
wide-kernel profile. Output ranges share the input and kernel and
preserve the addition order for every sample. The standard small
kernel stays serial under the worker threshold.

```sh
GOMAXPROCS=4 go test ./spectrum -run '^$' -bench '^BenchmarkProcess$' -benchmem -benchtime=350ms -count=5
```

## Synthesis catalog indexing experiment

We tested atomic and molecular indexes that grouped consecutive catalog
entries by their wavelength and maximum wing radius. The indexes skipped
groups outside the synthesis interval and preserved catalog order for
selected lines. We removed the experimental SDK API after benchmarking.

The table shows medians of seven serial runs on an Apple M2 using the
same prepared Arcturus atmosphere and full pinned catalogs. Timing ended
at the output-block callback and excluded parsing, index construction,
and file writing. Building both indexes took 7.02 ms and allocated
about 705 KiB. Per-run Go allocations were the same for both paths.

| Window | Step | Intervals | Catalog scan | Reused indexes | Time saved |
| --- | ---: | ---: | ---: | ---: | ---: |
| 20 Å | 0.02 Å | 3 | 94.23 ms | 86.57 ms | 8.1% |
| 250 Å | 0.02 Å | 25 | 1.075 s | 1.021 s | 5.0% |
| 1,000 Å | 0.10 Å | 100 | 1.990 s | 1.763 s | 11.4% |

In a separate end-to-end probe, the median of three four-target batches
went from 1.963 s to 1.897 s with indexing, a 3.3% reduction. Each target
synthesized 250 Å, and the four-worker driver reused the catalogs and
included spectrum broadening. The gain did not justify a public catalog
index API for the measured workloads.

Indexed spectra matched the pinned PFANT files in both Arcturus
reference windows. The 250 Å indexed parallel spectrum also matched
the serial catalog scan exactly at full precision.

## Concurrent catalog loading and shared line preparation

Compared GoFANT at `743446f` with the updated SDK on ARM64 Linux using
four Go scheduler threads. Startup loads the full atomic and molecular
catalogs. The single-target workloads run the complete Arcturus
pipeline through broadened spectra. The batch repeats the 250 Å
Arcturus target four times and shares the parsed catalogs through
synthesis. The batch timing ends at the raw spectra.

| Workload | Baseline time | Shared opacity prep only | Both changes | Baseline peak RSS | Updated peak RSS |
| --- | ---: | ---: | ---: | ---: | ---: |
| Catalog loading only | 501.1 ms | — | 332.8 ms | 103.5 MiB | 115.6 MiB |
| 20 Å, complete | 597.9 ms | 594.3 ms | 422.8 ms | 107.2 MiB | 116.5 MiB |
| 250 Å, complete | 885.6 ms | 857.9 ms | 685.0 ms | 143.3 MiB | 129.2 MiB |
| Four 250 Å targets through synthesis | 1.953 s | 1.827 s | 1.680 s | 160.3 MiB | 160.1 MiB |

Catalog figures are medians of seven process runs. Pipeline and batch
figures are medians of five after a warm-up of each build, with the
build order alternated. Peak RSS measures the complete process. The
standalone parsers overlap with a worker limit of two. The updated
pipeline passes a limit of four through to the SDK. The opacity-only
variant uses the updated opacity implementation and sets the catalog
loader limit to one. All output files matched the baseline byte for
byte.

Atomic lines now share atmospheric and partition terms by element for
each interval. Molecular lines share the per-layer velocity square
root within a prepared species. The sampled opacity formulas and
catalog accumulation order are preserved. The preparation changes
alone reduced the four-target batch time by 6.5%. The concurrent
loader reduced its own wall time by 34%, with an observed 12 MiB
increase in peak RSS.

## Single-spectrum ARM64 line-profile experiment

We benchmarked a prototype that specialized Go 1.27's ARM64
exponential for the negative arguments common in Doppler and Voigt
profiles. GoFANT uses the standard library exponential on all
architectures. Keeping the prototype would require maintaining
a copy of the Go approximation and carrying its license notice.

For one 6400–6650 Å spectrum at 0.02 Å spacing, the timed workflow
includes atmosphere and opacity interpolation, hydrogen profiles,
synthesis in 25 intervals, and Gaussian broadening. It uses the
bundled Arcturus composition for a 5777 K, log g 4.44, solar-metallicity
atmosphere. Input loading is outside the timer. These are medians of
seven warm runs per setting on an Apple M2 with Go 1.27.5.

| Workers | Standard exponential | ARM64 prototype | Wall time saved |
| ---: | ---: | ---: | ---: |
| 1 | 970 ms | 767 ms | 21% |
| 4 | 299 ms | 237 ms | 21% |
| 8 | 232 ms | 183 ms | 21% |

The prototype produced byte-identical raw and broadened wavelength,
flux, continuum, and normalized arrays for four targets in both
the 20 Å and 250 Å windows.

Use the local inputs described in the batch benchmark below to repeat
the timing with the standard exponential.

```sh
GOFANT_LOCAL_MOO=/path/to/grid.moo GOFANT_PFANT_INPUT_DIR=/path/to/arcturus-inputs \
  go test . -run '^$' -bench '^BenchmarkRunWideSpectrum$' -cpu 8 -benchtime 1x -count 7
```

## In-memory SDK batch scheduling

`Inputs.RunBatch` shares one worker budget across targets and their
wavelength intervals. The GoFANT timings include atmosphere
and opacity interpolation, hydrogen profiles, spectral synthesis, and
Gaussian broadening. Each batch repeats four stellar targets four times
using the pinned Arcturus composition, full catalogs, and the local
520-model MARCS opacity grid. Synthesis uses 0.02 Å samples and 10 Å
intervals. Broadening uses 0.04 Å samples and a 0.3 Å FWHM.

Wall times are medians of three warm batches per setting on an Apple M2
with Go 1.27.5 and four Go scheduler threads. The timer starts after
input loading. Peak RSS includes input loading and the three batches.
Checksums over the full-precision wavelengths and all three flux
columns, both raw and broadened, agreed across worker settings for
each window.

| Total workers | Targets in flight | 20 Å wall time | Peak RSS | 250 Å wall time | Peak RSS |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 1.395 s | 159 MiB | 15.298 s | 157 MiB |
| 4 | 1 | 0.809 s | 157 MiB | 4.807 s | 175 MiB |
| 4 | 2 | 0.429 s | 174 MiB | 4.401 s | 198 MiB |
| 4 | 4 | 0.385 s | 221 MiB | 4.267 s | 225 MiB |

At four workers, overlapping four targets delivered 2.10× the
throughput on the 20 Å window and 1.13× on the 250 Å window compared
with running one target at a time. The 250 Å window already has
25 intervals per target and keeps more workers busy within each
spectrum. Two concurrent targets saved most of the elapsed time
with lower peak memory in both windows.

To repeat the wall-time and allocation comparison, use the local MARCS
grid and a directory containing Arcturus's `main.dat` and pinned PFANT's
common run files (`absoru2.dat`, `hmap.dat`, `partit.dat`, `abonds.dat`,
`atoms.dat`, and `molecules.dat`). The runs use the built-in
dissociation template.

```sh
GOFANT_LOCAL_MOO=/path/to/grid.moo GOFANT_PFANT_INPUT_DIR=/path/to/arcturus-inputs \
  go test . -run '^$' -bench '^BenchmarkRunBatch$' -cpu 4 -benchtime 3x
```

## Remote MARCS grid access

One run against the published 520-model MARCS v1.0.0 grid compared
the HTTP range reader with the same grid on local disk. Model selection,
atmosphere layers, and opacity arrays agreed exactly for both targets.
The local header scan took about 60 ms. Downloading the complete
object would transfer about 241 MiB.

| Phase | HTTP requests | Response body bytes | Elapsed |
| --- | ---: | ---: | ---: |
| Open and scan model headers | 521 | 628,161 | 26.54 s |
| Exact solar target | 1 | 484,692 | 0.17 s |
| Off-grid target with eight distinct models | 8 | 3,877,536 | 1.20 s |

The header timing includes the one-byte size and ETag probe. Target
timings include comparison with local interpolation. This single network
measurement predates the compact header index. The command below opens
the grid by scanning headers unless an index is supplied.

```sh
GOFANT_REMOTE_MOO_URL=https://data.mssr87.org/gofant/marcs/grid/barbuy-pfant/v1.0.0/grid.moo \
GOFANT_LOCAL_MOO=/path/to/grid.moo \
go test -count=1 -v ./pfantio -run '^TestPublishedMOOGridHTTPRangeSource$'
```

A separate full download of the same public URL took **18.55 s** for
252,663,840 bytes. The downloaded file matched the local grid byte for
byte. On this connection, a single full download was faster than the
521-request header scan.

The compact index was **628,212 bytes**. With that index supplied
locally and the grid still on R2, startup took **42 ms median** over
three runs and made one remote grid request for the version probe.
Both targets again matched the local grid exactly.

After publishing the index alongside the grid, startup took **414 ms
median** over three runs. It used two requests and transferred 628,213
body bytes, including the one-byte grid probe. The solar and off-grid
results again matched the local grid. Add the index URL to the command
above to reproduce the hosted test.

```sh
export GOFANT_REMOTE_MOO_INDEX_URL=https://data.mssr87.org/gofant/marcs/grid/barbuy-pfant/v1.0.0/grid.moo.index
```

[Dataset manifest](https://data.mssr87.org/gofant/manifest.json)
[Generate a companion index](../reference/innewmarcs/README.md#generate-a-remote-grid-header-index)

### Remote opacity cache

`MOOGrid.CachedOpacityLoader` reuses encoded opacity records from the
same grid version. It evicts the least recently used records within the
configured byte budget and shares concurrent reads of the same record.
Each lookup decodes its own result so the caller owns its slices.

The benchmark uses the hosted MARCS grid and header index with the same
16 targets, four workers, spectral inputs, and sampling as the
[in-memory SDK batch](#in-memory-sdk-batch-scheduling). Each measurement
begins with an empty opacity cache and includes interpolation through
broadened spectra. The clock starts after opening the grid and reading
the local catalogs. Peak RSS covers the whole process on an Apple M2.
Times and peak RSS are medians of three runs per configuration.

| Wavelength span | Uncached wall time | Cached wall time | Speedup | Uncached peak RSS | Cached peak RSS |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 20 Å | 14.91 s | 4.14 s | 3.60× | 191 MiB | 216 MiB |
| 250 Å | 21.84 s | 7.54 s | 2.90× | 192 MiB | 245 MiB |

A 16 MiB budget retained 25 records totaling 11.56 MiB. It reduced
requests from 100 to 25 and the HTTP response bodies from 46.22 to
11.56 MiB per batch. The full-precision wavelength and flux checksums
matched between both configurations for each window. Running the four
distinct targets once sent 25 requests in both configurations. In one
20 Å batch with a 4 MiB budget, eviction left 99 requests. The cache
budget covers retained records and peak RSS includes the whole pipeline.

Use the local Arcturus inputs from the batch benchmark and set
`GOFANT_REMOTE_MOO_URL` and `GOFANT_REMOTE_MOO_INDEX_URL` to the versioned
grid and companion index URLs in the dataset manifest.

```sh
GOFANT_PFANT_INPUT_DIR=/path/to/arcturus-inputs GOMAXPROCS=4 \
  go test . -run '^$' -bench '^BenchmarkRunRemoteOpacityBatch$' -benchtime 1x -count 3
```
