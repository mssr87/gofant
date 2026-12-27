# Full PFANT innewmarcs reference

The container compiles the complete `innewmarcs` executable and `pfantlib` from PFANT commit `49f397fa38a3e2917e4167a387bb716bd089638d`. The Dockerfile pins GNU Fortran 12, verifies both source files by SHA-256, and compiles for little-endian direct-access files with floating-point contraction disabled. [Pinned PFANT source](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d/fortran)

The grid has eight synthetic models and uses PFANT's own `write_mod_record`. The two metallicities have different temperature grids, and gravity ranges depend on both metallicity and temperature. Half of the models have an extra outer layer. The exact case selects one record repeatedly. The off-grid case selects eight records and exercises alignment before interpolation. The outside case targets a gravity below the range of one selected temperature group. With `--allow F`, the script records the nonzero exit status after verifying PFANT rejected the target without writing a model. With `--allow T`, it verifies PFANT warned and saves its selected indices and binary output. All runs use `--opa F --asc F --explain T`.

From the repository root, regenerate into a temporary directory and compare with the checked-in fixtures.

```sh
docker build -t gofant-innewmarcs-reference reference/innewmarcs
work=$(mktemp -d)
docker run --rm --network none gofant-innewmarcs-reference > "$work/fixtures.tar" &&
mkdir "$work/fixtures" &&
tar -xf "$work/fixtures.tar" -C "$work/fixtures" &&
diff -r pfantio/testdata/innewmarcs "$work/fixtures"
```

The Go test reads the same little-endian `grid.mod`, supplies the target coordinates from each `main.dat` as typed parameters, and compares all eight selected model indices and the entire emitted `modeles.mod`. The Go entry points are the grid reader, atmosphere library, and model writer. The full Fortran executable establishes the reference. The Go test needs no Docker, compiler for Fortran, or external dataset.

PFANT estimates how many outer layers to drop from the first log optical depth using a step of 0.1. GoFANT locates the shared starting coordinate directly and checks that the remaining layers agree within a tolerance for legacy rounding. This also works when shared coordinates are irregularly spaced. A grid that would require resampling along the depth axis produces an error. [PFANT layer alignment](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L352-L410)

Use `go test ./atmosphere -run '^$' -bench BenchmarkInterpolateRepeated -benchmem` to compare repeated interpolation with and without a prepared grid. Grid preparation copies the input and runs outside the timed section.

## Bundled PFANT grid regression

```sh
sh reference/innewmarcs/check-bundled.sh
```

This opt-in check downloads the pinned upstream `data/common/grid.mod`,
verifies its SHA-256, and compares the original Fortran executable with
GoFANT at 4250 K, log gravity 1.75, and [Fe/H] −2.0. The programs must select
the same source records and emit byte-identical `modeles.mod` files with
49 layers. The previous relative-only tolerance rejected this case because
two corresponding log depths near −1.5 differ by about `2.38e-7`. The
ordinary Go suite covers those stored depth values and a near-zero pair
with opposite signs using synthetic models. [Compatibility decision](../../docs/pfant-compatibility.md#match-layers-by-stored-optical-depth)

## Local MARCS grid validation

Run the optional comparison against the ignored `grid.moo` in the repository root.

```sh
sh reference/innewmarcs/check-local.sh
# Or supply a path to a copy of the grid
sh reference/innewmarcs/check-local.sh /path/to/grid.moo
```

The script builds the pinned Docker image, mounts the input read-only, and compares the two programs on the cases below. It runs both the models-only path on an extracted grid and the opacity path on the original grid. The selected targets require a grid with the solar model and points bracketing the off-grid target. These checks are opt-in. The ordinary Go tests use small synthetic inputs.

The models-only path also compares `modeles.asc`, PFANT's Turbospectrum
export. The solar and off-grid files match byte for byte.

The local `grid.moo` used here is [MARCS grid v1.0.0](https://data.mssr87.org/gofant/marcs/grid/barbuy-pfant/v1.0.0/grid.moo). The local file matches the [dataset manifest](https://data.mssr87.org/gofant/manifest.json), with 252,663,840 bytes and SHA-256 `a148e149a61211f717a295cdb4f3cf6062188ddf754b7a1a6720f2eadd88385d`. Its 520 models share the same 56 log optical depths from −5 to 2, with both 0.1 and 0.2 steps.

For the models-only comparison, copy the first 1,200 bytes of each 485,892-byte record and append a 1,200-byte end record beginning with the little-endian integer 9999 and padded with zeros. The extracted grid had SHA-256 `8963e1a6dbad9402e2541eb1b1d5697da64ffd45b864cb973414e6a889173fba`. All copies and outputs were kept outside the repository.

Pinned PFANT (`--opa F`) and GoFANT selected the same source indices and emitted byte-identical `modeles.mod` files for the exact solar target (5777 K, log g 4.44, [Fe/H] 0) and an off-grid target (5625 K, log g 2.75, [Fe/H] −0.25) that selected eight models. This comparison covers atmospheric model interpolation using the shared depth coordinates.

## Opacity output

The same solar and off-grid targets also matched the pinned PFANT executable with `--opa T`. The opt-in test compares the selected records and the full `modeles.mod` and `modeles.opa` outputs byte for byte, including all 1,071 wavelengths, all layer fields, and the absorption and scattering values. `modeles.opa` stores absorption and scattering divided by the interpolated standard opacity for each layer.

Use `go test ./atmosphere -run '^$' -bench '^BenchmarkInterpolateWithOpacity$' -benchmem` to measure one-model and eight-model opacity queries on a prepared grid with 56 layers and 1,071 wavelengths. Table setup, grid preparation, and file I/O are outside the timed section.

The `.moo` records supply pressures via the embedded model, plus standard opacity, wavelength-dependent absorption and scattering, and abundances. The pinned build emits zeros for the five `.opa` columns that `.moo` does not supply: radius, continuum optical depth, temperature, density, and microturbulence. GoFANT emits those zeros explicitly. [PFANT opacity reader and writer](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L4722-L4908)

As in PFANT, GoFANT takes the abundance header from the first selected model. It checks that all selected wavelength grids match before blending. GoFANT applies one shared depth alignment to pressure and opacity. When outer layers are trimmed in opacity mode, PFANT calls the pressure shift twice. The local reference grid has a common depth axis, so that difference is outside the real-grid comparison. A synthetic test covers trimming and confirms that the opacity reader loads only the distinct selected payloads. [PFANT alignment source](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L352-L410)

The synthetic regression uses depth-varying pressures and two selected models that start one layer apart. At the first shared depth, both input models have electron and gas pressures of 4 and 8 dyn/cm². GoFANT returns 4 and 8, as does pinned PFANT with opacity disabled. Pinned PFANT with opacity enabled returns approximately 4.899 and 9.798 because it takes pressure from one layer deeper in the shifted model. The remainder of the `.mod` and `.opa` fields, including the opacity ratios, matched byte for byte after excluding the pressure fields. The test checks the expected pressures at every shared depth so a double shift cannot pass unnoticed.

## Generate a remote grid header index

Generate this optional file to reduce remote startup requests. Callers
using `pfantio.ReadMOOGrid` can use their existing `grid.moo` directly.

Use the exact bytes of the published grid. Verify a local copy against
the checksum in the dataset manifest before building the companion
index. The `-version` value is the published object's strong ETag,
including its quotes.

```sh
go run reference/innewmarcs/write-moo-index.go \
  -version '"2250afcf0c16cc87327f9fe8d4ca82b1"' grid.moo > /tmp/grid.moo.index
```

This example uses the ETag observed for the [published MARCS v1.0.0 grid](https://data.mssr87.org/gofant/marcs/grid/barbuy-pfant/v1.0.0/grid.moo).
Generate a new index for each new grid object version. The index stores
the original model headers in record order with the source size and
version. Supply it from local storage or host it alongside that
version's grid.

To exercise the indexed path against R2, add
`GOFANT_LOCAL_MOO_INDEX=/tmp/grid.moo.index` to the
[remote comparison command](../../docs/pfant-comparisons.md#remote-marcs-grid-access).
Pass `GOFANT_REMOTE_MOO_INDEX_URL` to fetch the hosted index instead.
Its URL is listed under `header_index` for the published MARCS version.
[SDK usage](../../docs/usage.md#load-from-another-source)
