# Contributing to GoFANT

GoFANT is the Go SDK for stellar spectral synthesis. See the
[project overview](docs/project-overview.md) and the
[PFANT compatibility decisions](docs/pfant-compatibility.md) for the
scientific scope and the behavior the SDK deliberately preserves or changes.

## Check a change locally

Use the Go version specified in [go.mod](go.mod) or newer. From the
repository root, format the Go files you changed and run:

```sh
go test ./...
go vet ./...
go test -race ./...
```

The tests use checked-in fixtures and synthetic data. The race detector
requires a platform with Go race support and a C toolchain. Pull requests
and pushes to `main` run formatting, tests, vet, and the race detector in
[GitHub Actions](.github/workflows/ci.yml).

## Compare with pinned PFANT

Run the [PFANT reference workflow](.github/workflows/pfant-reference.yml)
from the repository's Actions tab when checking numerical changes or
preparing a release. It builds the reference images, checks the hosted
MARCS grid's SHA-256, and saves the setup and comparison logs in the
`pfant-reference-logs` artifact.
The regular CI checks run with the checked-in fixtures.

To reproduce the reference checks locally, use Docker and network access
to build the pinned images. Run these commands from the repository root.

```sh
sh reference/pfant-numerics/generate.sh --check
sh reference/pfant-numerics/generate-synthesis.sh --check
sh reference/pfant-numerics/generate-nulbad.sh --check
sh reference/innewmarcs/check-bundled.sh
sh reference/innewmarcs/check-local.sh /path/to/grid.moo
sh reference/hydro2/check-solar.sh
sh reference/pfant/check-handoff.sh /path/to/grid.moo
sh reference/pfant/check-arcturus.sh /path/to/grid.moo
```

The commands that take a grid path use the MARCS grid described in
[dataset provenance](docs/datasets.md#marcs-atmosphere-grids). Verify its
checksum against the dataset manifest before comparing results.
See the [numerical fixture guide](reference/pfant-numerics/README.md) to
check or regenerate the smaller Fortran fixtures.

## Report a numerical discrepancy

Include the GoFANT version or commit, Go version and platform, and the
PFANT revision used for comparison. Identify the dataset versions or
checksums, the stellar parameters, wavelength span and step, and any
nondefault calculation options. Share the smallest reproducible input
and the first output value or file record that differs. If the difference
relates to an open validation issue, link it in the report.
