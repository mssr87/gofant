# GoFANT project overview

The Go SDK covers the four PFANT stages from atmosphere interpolation to
broadened spectra. Callers can use stages independently and exchange
PFANT-format files with `pfantio` or run the full workflow in memory
through `gofant.Inputs.Run`. `Inputs.RunBatch` runs independent targets
with one shared worker budget and delivers complete spectra in input
order. The runnable examples demonstrate the SDK. A standalone CLI
would be a separate consumer of the SDK.
[SDK usage](usage.md) · [Pinned PFANT comparisons](pfant-comparisons.md)

The scientific packages work with typed models, catalogs, and spectra.
File parsing and formatting live in `pfantio`. `ReadPFANTRun` loads
PFANT inputs from a caller-supplied opener. Callers can reuse parsed
catalogs and a prepared MARCS grid, or resume from a saved atmosphere
and hydrogen profiles. Worker limits apply to atmosphere batches,
hydrogen transitions, wavelength intervals, and broadening. The SDK
also streams raw wavelength intervals and writes legacy spectrum files.
[PFANT compatibility decisions](pfant-compatibility.md)

## Implementation order

The SDK was implemented in these stages.

1. **Numerical primitives.** Establish shared bracketing and interpolation and compare them with pinned PFANT.
2. **`innewmarcs`.** Interpolate stellar atmosphere models and opacity tables, which describe how matter absorbs and scatters radiation.
3. **`hydro2`.** Generate hydrogen line profiles and flux diagnostics with both Stark options, optional resonance damping, and uniform or depth-dependent microturbulence. The SDK reads PFANT inputs and writes the profile files used by synthesis. [Hydrogen reference](../reference/hydro2/README.md)
4. **`pfant`.** Combine atmosphere models with hydrogen, atomic, and molecular line data. The SDK supports bounded parallel synthesis over wavelength intervals and can stream legacy spectrum files. [Synthesis reference](../reference/pfant/README.md)
5. **`nulbad`.** Resample spectra, optionally convert absolute flux to per-angstrom units, and apply Gaussian broadening. [SDK usage](usage.md#broaden-and-resample-a-pfant-spectrum)
6. **Orchestration.** Run the four stages with one typed SDK call and reuse the prepared inputs for serial or parallel target batches. [Pipeline usage](usage.md#run-the-full-pipeline)

See the [session check-ins](progress/README.md) for completed work, evidence, and open items.

## Remote MARCS grid access

The `httpio` SDK package lets callers pass a versioned HTTP object to
`pfantio.ReadMOOGrid` and fetch model headers and selected opacity tables
without a local copy. Callers can opt into faster remote startup with
`pfantio.ReadMOOGridWithIndex` and a companion file. The standard
`ReadMOOGrid` path works with the existing grid alone. With a hosted
index, the indexed path uses one grid probe and one index fetch.
Remote batches can also reuse encoded opacity records through the
optional, byte-bounded `MOOGrid.CachedOpacityLoader`.
[SDK usage](usage.md#load-from-another-source) · [Remote benchmarks](pfant-comparisons.md#remote-marcs-grid-access) · [Tracking issue #6](https://github.com/mssr87/gofant/issues/6)

## Future distributed batches

A grid of synthetic spectra for many stellar parameter sets is a candidate
for distribution. Each worker can run a complete target with the same
GoFANT library and pinned dataset versions. Keeping the stages for a target
on one worker avoids transferring intermediate models and profiles. Workers
can reuse local datasets or read versioned remote inputs through a range
adapter when that access pattern makes sense.

Use the validated single-machine pipeline as the baseline. Compare total
throughput and data-transfer overhead with a local bounded batch. Record
the inputs and dataset checksums with each job so a retry can reproduce
the result.
