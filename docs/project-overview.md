# GoFANT project overview

The current implementation covers the models-only `grid.mod` path and the
`grid.moo` opacity path of `innewmarcs`. Run `go test ./...` for the
synthetic checks. If you have a local `grid.moo`, you can also run the
[opt-in MARCS grid comparison](../reference/innewmarcs/README.md#local-marcs-grid-validation).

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
3. **`hydro2` (next).** Generate hydrogen line profiles from an atmosphere model. Trace the inputs and outputs of one profile and capture a pinned Fortran reference for it.
4. **`pfant`.** Combine atmosphere models and spectral line data to synthesize stellar spectra.
5. **`nulbad`.** Broaden and resample spectra.
6. **Orchestration.** Connect the stages through high-level SDK and CLI entry points.

See the [session check-ins](progress/README.md) for completed work, evidence, and open items.
