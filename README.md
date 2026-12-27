# gofant
A modern Go reimplementation of PFANT for efficient, parallel stellar spectral synthesis.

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

Run an example with hosted inputs from a checkout.

```sh
go run ./examples arcturus
```

The [SDK guide](docs/usage.md#run-the-full-pipeline) lists all six examples,
the inputs for each stage, and the `pfantio` adapters for legacy PFANT files.
[Dataset provenance](docs/datasets.md)

## Verify the results

Run the Go tests from a checkout. The normal suite uses checked-in fixtures.

```sh
go test ./...
```

See the [pinned PFANT comparisons](docs/pfant-comparisons.md) for numerical
validation, runtime, and peak memory by stage and for the
[complete workflow through broadening](docs/pfant-comparisons.md#nulbad-and-the-complete-pipeline).
The [project overview](docs/project-overview.md) tracks the implementation
and upcoming SDK work. See the [contributor guide](CONTRIBUTING.md) for
CI checks and instructions for reproducing the Fortran comparisons.
