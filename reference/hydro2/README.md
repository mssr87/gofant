# Hydrogen profile reference

Run this command from the repository root.

```sh
sh reference/hydro2/check-solar.sh
```

This optional comparison requires Go, Docker, and network access to build
the reference image. The normal Go tests use synthetic inputs and run
without Docker, Fortran, or scientific datasets.

The image compiles PFANT commit
[`49f397fa38a3e2917e4167a387bb716bd089638d`](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d)
with gfortran 12. It checks source and dataset hashes and copies the bundled
solar and metal-poor atmosphere records with their end marker into separate
`modeles.mod` files. It uses the bundled `absoru2.dat` table. It runs solar
H-alpha and H-gamma in separate processes to cover both Stark tables, and
runs metal-poor H-alpha to check a second atmosphere and composition.

The depth-varying case gives PFANT a linear microturbulence profile, and
Go evaluates the same two knots at the atmosphere layers before calling
the SDK. The alpha-enhanced cases use a temporary copy of `absoru2.dat`
with the oxygen abundance record aligned to the original Fortran field
widths. This gives the reader an oxygen mass of 16 and exercises its
mass-based alpha enhancement. The original file is also tested as supplied.

The trace adds writes immediately before and after the original `ameru`
call and at the entrance to the resonance convolution in `raiehu`. It
records the layer neutral hydrogen density and microturbulence, normalized
Stark coefficients, damping and width, broadened coefficients, line
metadata, wavelength offsets, and integrated optical depths with enough
digits to round-trip binary64 values. The traced build must write
byte-identical profile files for all cases. All generated files stay in
a temporary directory.

The Go test checks individual stages with traced inputs. It also calls
`hydrogen.CalculateProfiles` with the reference atmospheres, transition
data, ionization table, and configured microturbulence. The solar call
requests both lines together. It compares the resulting depths and then
uses `pfantio.WriteHydrogenProfile` to check the complete files byte for
byte against the original output. The two solar profiles each cover 56
layers and 46 wavelengths. The metal-poor profile covers 50 layers and 46
wavelengths. Go preserves the small negative reference depths produced by
surface extrapolation.

For the alpha-enhanced atmosphere, the Go serial and two-worker results
are exactly equal and match fresh Fortran runs byte for byte. The harness
also runs both lines consecutively in one Fortran process. Its first line
matches the fresh run. Its second differs because the abundance adjustment
modifies the previously adjusted table.

The suite checks all five documented Balmer lines. Solar H-alpha and
H-gamma exercise every combination of quasistatic or Griem broadening and
resonance damping on or off. It compares continuum opacity, continuum
optical depth, and flux, and exercises both disk-integrated quadratures
and intensity at a specified disk position. The disk-position case reads
the original `main.dat` and `hmap.dat` and uses quadratic microturbulence
interpolation. A separate solar H-alpha case combines that interpolation
with `--zph 11.7`. Its printed profile matches byte for byte and the
harness also compares the flux diagnostics.

Run the layer broadening and worker-count benchmarks with this command.

```sh
go test ./hydrogen -run '^$' -bench 'Benchmark(HydrogenProfile|CalculateProfilesWorkers)' -benchmem
```
