# GoFANT project overview

The SDK covers atmosphere interpolation with `grid.mod` and `grid.moo`,
hydrogen profiles and flux diagnostics, spectral synthesis, and
`nulbad` resampling and broadening with PFANT-compatible files. The
standalone CLI and orchestration are future milestones. Run `go test ./...` for the synthetic checks.
[Pinned PFANT comparisons](pfant-comparisons.md)

## Atmosphere model compatibility

**Optical-depth alignment differs intentionally from PFANT.** PFANT's
`innewmarcs` uses a fixed step of 0.1 in log Rosseland optical depth to
estimate how many outer layers to trim. GoFANT locates the shared starting
depth in the model coordinates and verifies that the retained layers match
within a tolerance for legacy floating-point rounding. Shared coordinates can be
unevenly spaced. If the models need resampling to align, GoFANT returns an
error. The three synthetic reference cases produce the same `modeles.mod`
bytes as PFANT. [PFANT alignment source](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L352-L410) · [Reference cases](../reference/innewmarcs/README.md)

The opacity path reads model headers first and loads tables only for the
selected models. Its `modeles.opa` output uses zero for layer fields that
the `.moo` format omits, matching the pinned PFANT build on the local
reference grid. [Opacity reference details](../reference/innewmarcs/README.md#opacity-output)

See [PFANT compatibility decisions](pfant-compatibility.md) for the reasons
behind behavioral differences and the evidence used to verify them.

## Implementation order

1. **Numerical primitives.** Establish shared bracketing and interpolation and compare them with pinned PFANT.
2. **`innewmarcs`.** Interpolate stellar atmosphere models and opacity tables, which describe how matter absorbs and scatters radiation.
3. **`hydro2`.** Generate hydrogen line profiles and flux diagnostics with both Stark options, optional resonance damping, and uniform or depth-dependent microturbulence. The SDK reads PFANT inputs and writes the profile files used by synthesis. [Hydrogen reference](../reference/hydro2/README.md)
4. **`pfant`.** Combine atmosphere models with hydrogen, atomic, and molecular line data. The SDK supports bounded parallel synthesis over wavelength intervals and can stream legacy spectrum files. [Synthesis reference](../reference/pfant/README.md)
5. **`nulbad`.** Resample spectra, optionally convert absolute flux to per-angstrom units, and apply Gaussian broadening. [SDK usage](usage.md#broaden-and-resample-a-pfant-spectrum)
6. **Orchestration.** Connect the stages through high-level SDK and CLI entry points.

See the [session check-ins](progress/README.md) for completed work, evidence, and open items.

## Remote MARCS grid access

Evaluate an optional HTTP range reader for `pfantio.ReadMOOGrid`. It would
let callers read model headers and selected opacity tables from a versioned
remote object without keeping a local copy or loading the whole grid into
memory. The main design question is how to limit the number of requests
during the initial header scan. [Tracking issue #6](https://github.com/mssr87/gofant/issues/6)

## Future distributed batches

A grid of synthetic spectra for many stellar parameter sets is a candidate
for distribution. Each worker can run a complete target with the same
GoFANT library and pinned dataset versions. Keeping the stages for a target
on one worker avoids transferring intermediate models and profiles. Workers
can reuse local datasets or read versioned remote inputs through a range
adapter when that access pattern makes sense.

Evaluate this after the full synthesis pipeline is validated on one
machine. Compare total throughput and data-transfer overhead with a local
bounded batch. Record the inputs and dataset checksums with each job so a
retry can reproduce the result.
