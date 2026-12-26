# gofant
A modern Go reimplementation of PFANT for efficient, parallel stellar spectral synthesis.

## Quick start

GoFANT currently ships as a Go library for stellar atmosphere interpolation,
hydrogen line profiles, and spectral synthesis.
Run the tests from a local checkout with Go 1.27.5 or later.

```sh
go test ./...
```

To interpolate an atmosphere from in-memory models, import
`github.com/mssr87/gofant/atmosphere` and call
`atmosphere.Interpolate(models, target, atmosphere.Options{})`.
Follow the [runnable examples](docs/usage.md) to try it with synthetic
models or [load a published MARCS grid](docs/usage.md#load-a-pfant-grid)
with the `pfantio` package. You can also [calculate hydrogen line profiles](docs/usage.md#calculate-a-hydrogen-line-profile)
and [stream synthesized spectra to PFANT files](docs/usage.md#stream-spectrum-files-with-bounded-parallelism).

For the reference dataset and optional PFANT check, see the [MARCS grid comparison](docs/usage.md#run-the-marcs-grid-comparison).
See [PFANT comparisons](docs/pfant-comparisons.md) for performance and output parity across the synthesis pipeline.
The [project overview](docs/project-overview.md) tracks what is implemented
and what comes next.
