# gofant
A modern Go reimplementation of PFANT for efficient, parallel stellar spectral synthesis.

## Quick start

GoFANT currently ships as a Go library for stellar atmosphere interpolation.
Run the tests from a local checkout with Go 1.27.5 or later.

```sh
go test ./...
```

To interpolate an atmosphere from in-memory models, import
`github.com/mssr87/gofant/atmosphere` and call
`atmosphere.Interpolate(models, target, atmosphere.Options{})`.
Follow the [runnable example](docs/usage.md#interpolate-a-model) to try it
with two synthetic models. The CLI is still planned.

For a local `grid.moo`, see the [opt-in PFANT comparison](reference/innewmarcs/README.md#local-marcs-grid-validation).
The [project overview](docs/project-overview.md) tracks what is implemented
and what comes next.
