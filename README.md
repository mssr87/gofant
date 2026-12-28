# gofant
A Go SDK for stellar spectral synthesis based on PFANT.

## Use the Go SDK

GoFANT covers the workflow from MARCS atmosphere models to broadened
spectra. Use the [pipeline API](docs/usage.md#run-the-full-pipeline) to
generate a spectrum from a target and prepared inputs, or
[run a batch](docs/usage.md#run-a-batch-of-targets) with one worker budget
shared across targets. Each stage is also available as a Go package.

| PFANT stage | Go package | What it does |
| --- | --- | --- |
| `innewmarcs` | `atmosphere` | [Interpolate a MARCS atmosphere](docs/usage.md#load-a-pfant-grid) for the requested stellar parameters, with optional opacity tables. |
| `hydro2` | `hydrogen` | [Calculate hydrogen line profiles](docs/usage.md#calculate-a-hydrogen-line-profile) and flux diagnostics from an atmosphere. |
| `pfant` | `synthesis` | [Synthesize spectra](docs/usage.md#calculate-a-continuum-spectrum) with continuum, hydrogen, atomic, and molecular absorption. [Stream wavelength blocks](docs/usage.md#stream-spectrum-files-with-bounded-parallelism) with a configurable worker limit. |
| `nulbad` | `spectrum` | [Resample and broaden a spectrum](docs/usage.md#broaden-and-resample-a-pfant-spectrum), with optional conversion of absolute flux to per-angstrom units. |

Use Go 1.27.5 or later. Add GoFANT to your Go module with

```sh
go get github.com/mssr87/gofant
```

From a checkout, run an example with hosted inputs over HTTPS. The example
prints a summary of the broadened spectrum.

```sh
go run ./examples arcturus
```

Use `go run ./examples --help` to list the six setups. The
[SDK guide](docs/usage.md) covers local and remote inputs, the
`pfantio` adapters for legacy files, and running your own pipeline.
[Dataset provenance](docs/datasets.md)

## Verify the results

Run the Go tests from a checkout. The normal suite uses checked-in fixtures.

```sh
go test ./...
```

The [PFANT comparisons](docs/pfant-comparisons.md) cover numerical
validation, runtime, and peak memory for individual stages and the
full pipeline. See the [compatibility decisions](docs/pfant-compatibility.md)
for differences from pinned PFANT. For local verification and CI, see the
[contributor guide](CONTRIBUTING.md).

GoFANT source is licensed under [GPL-3.0-or-later](LICENSE).
