# gofant
A modern Go reimplementation of PFANT for efficient, parallel stellar spectral synthesis.

The current implementation covers the models-only `grid.mod` path and the
`grid.moo` opacity path of `innewmarcs`. Run `go test ./...` for the
synthetic checks. If you have a local `grid.moo`, you can also run the
[opt-in MARCS grid comparison](reference/innewmarcs/README.md#local-marcs-grid-validation).

## Atmosphere model compatibility

**Optical-depth alignment differs intentionally from PFANT.** PFANT's
`innewmarcs` uses a fixed step of 0.1 in log Rosseland optical depth to
estimate how many outer layers to trim. GoFANT locates the shared starting
depth in the model coordinates and verifies that the retained layers match
within the precision of the legacy binary format. Shared coordinates can be
unevenly spaced. If the models need resampling to align, GoFANT returns an
error. The three synthetic reference cases produce the same `modeles.mod`
bytes as PFANT. [PFANT alignment source](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L352-L410) · [Reference cases](reference/innewmarcs/README.md)

The opacity path reads model headers first and loads tables only for the
selected models. Its `modeles.opa` output uses zero for layer fields that
the `.moo` format omits, matching the pinned PFANT build on the local
reference grid. [Opacity reference details](reference/innewmarcs/README.md#opacity-output)
