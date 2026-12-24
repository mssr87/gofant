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
diff -r internal/pfantio/testdata/innewmarcs "$work/fixtures"
```

The Go test reads the same little-endian `grid.mod`, supplies the target coordinates from each `main.dat` as typed parameters, and compares all eight selected model indices and the entire emitted `modeles.mod`. The Go entry points are the grid reader, atmosphere library, and model writer. The full Fortran executable establishes the reference. The Go test needs no Docker, compiler for Fortran, or external dataset.

PFANT estimates how many outer layers to drop from the first log optical depth using a step of 0.1. GoFANT locates the shared starting coordinate directly and checks that the remaining layers agree to binary32 precision. This also works when shared coordinates are irregularly spaced. A grid that would require resampling along the depth axis produces an error. [PFANT layer alignment](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L352-L410)

Use `go test ./atmosphere -run '^$' -bench BenchmarkInterpolateRepeated -benchmem` to compare repeated interpolation with and without a prepared grid. Grid preparation copies the input and runs outside the timed section.

## Local MARCS grid validation

Run the optional comparison against the ignored `grid.moo` in the repository root.

```sh
sh reference/innewmarcs/check-local.sh
# Or supply a path to a copy of the grid
sh reference/innewmarcs/check-local.sh /path/to/grid.moo
```

The script builds the pinned Docker image, mounts the input read-only, creates a models-only grid in the container, and compares the two programs on the cases below. The selected targets require a grid with the solar model and points bracketing the off-grid target. Keep these checks opt-in when changing model selection, alignment, or binary I/O. The ordinary Go tests use the small synthetic fixtures.

A local `grid.moo` with SHA-256 `a148e149a61211f717a295cdb4f3cf6062188ddf754b7a1a6720f2eadd88385d` contained 520 models. All shared the same 56 log optical depths from −5 to 2, with both 0.1 and 0.2 steps.

For the models-only comparison, copy the first 1,200 bytes of each 485,892-byte record and append a 1,200-byte end record beginning with the little-endian integer 9999 and padded with zeros. The extracted grid had SHA-256 `8963e1a6dbad9402e2541eb1b1d5697da64ffd45b864cb973414e6a889173fba`. All copies and outputs were kept outside the repository.

Pinned PFANT (`--opa F`) and GoFANT selected the same source indices and emitted byte-identical `modeles.mod` files for the exact solar target (5777 K, log g 4.44, [Fe/H] 0) and an off-grid target (5625 K, log g 2.75, [Fe/H] −0.25) that selected eight models. This comparison covers atmospheric model interpolation using the shared depth coordinates.
