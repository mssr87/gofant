# PFANT compatibility decisions

These decisions use PFANT commit `49f397fa38a3e2917e4167a387bb716bd089638d` as
the reference. The [atmosphere](../reference/innewmarcs/README.md),
[hydrogen](../reference/hydro2/README.md), and
[synthesis](../reference/pfant/README.md) reference tests record the fixtures
and observed outputs.

## Match layers by stored optical depth

PFANT estimates how many outer layers to trim using a fixed spacing of 0.1
in log Rosseland optical depth. GoFANT finds the shared starting depth in the
stored coordinates, then checks the retained layers using a tolerance based
on binary32 rounding. This supports unevenly spaced grids when their depth
coordinates agree. If the coordinates still differ after trimming, GoFANT
returns an error. Resampling would require a separate decision about how to
interpolate the layer quantities. The local 520-model MARCS grid uses both
0.1 and 0.2 steps, and all its models share the same depth coordinates.
[PFANT alignment source](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L352-L410) · [Validation issue #2](https://github.com/mssr87/gofant/issues/2)

The 525-model grid bundled with PFANT has legacy rounding differences between
corresponding depths, including near zero. The largest spread at the same
nominal depth in that grid is about `3.58e-7`. GoFANT uses an absolute
tolerance floor of `4 × 2^-23` (about `4.77e-7`) alongside the existing
relative allowance. The floor covers the observed spread and is much smaller
than the grid's 0.1 depth step. GoFANT keeps the original depth values for
interpolation. [Bundled grid regression](../reference/innewmarcs/README.md#bundled-pfant-grid-regression)

## Shift pressure once when trimming outer layers

PFANT's opacity path shifts electron and gas pressure a second time after
shifting them alongside the other model fields. GoFANT applies the same
single trim to pressures and opacity tables so they describe the same
physical depth.

In the synthetic comparison, both input models had electron and gas
pressures of 4 and 8 dyn/cm² at the first shared depth. GoFANT and PFANT's
models-only mode returned 4 and 8. PFANT's opacity mode returned about 4.899
and 9.798. The other output fields matched. The local MARCS grid requires no
trimming, and both programs' outputs matched byte for byte for the solar and
off-grid targets on that grid.
[Pressure regression and reference results](../reference/innewmarcs/README.md#opacity-output) · [Validation issue #1](https://github.com/mssr87/gofant/issues/1)

## Require matching opacity wavelength grids

PFANT takes the wavelength header from the first selected model and blends
the other tables by position. GoFANT checks the standard wavelength and the
full list of sampled wavelengths before blending. Two values at the same
array index must refer to the same physical wavelength. GoFANT returns an
error when a selected model has a different grid. It retains the first
selected model's abundance header, as PFANT does.
[PFANT interpolation source](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90#L447-L475) · [Validation issue #3](https://github.com/mssr87/gofant/issues/3)

## Write explicit placeholders for missing opacity fields

The `.moo` format supplies opacity tables and model pressures. It omits five
fields in the `.opa` layer layout: radius, continuum optical depth,
temperature, density, and microturbulence. The pinned Fortran executable
wrote zeros for those fields in both local reference cases. GoFANT writes
those placeholders explicitly to match the observed output. They indicate
values unavailable through this input format.
[Opacity format and reference results](../reference/innewmarcs/README.md#opacity-output) · [Validation issue #4](https://github.com/mssr87/gofant/issues/4)

## Keep out-of-range policy at the API boundary

PFANT warns or stops when a target is beyond an endpoint by more than its
tolerance. GoFANT exposes that outcome through the selection's `Outside`
flag and returns an error by default. Callers can opt into PFANT's endpoint
selection with `AllowOutside` and decide how to report the condition. The
scientific library can therefore be used without a logger or process exit.
[Reference cases for both settings](../reference/innewmarcs/README.md) · [Validation issue #5](https://github.com/mssr87/gofant/issues/5)

## Keep hydrogen partition interpolation inside its table

When `hydro2` uses its hydrogen partition table, it interpolates over three
neighboring values per axis. PFANT can select values past the table at
some exact knots near the edge. GoFANT keeps the three-point stencil inside
the table and reproduces the tabulated value at the knot. It returns an error
if a layer needs the table and its coordinates are outside it.
[PFANT table and interpolation source](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L1770-L1846) · [Solar H-alpha reference](../reference/hydro2/README.md)

## Preserve the Stark regime dependency between layers

PFANT uses the upper hydrogen level squared in the first layer's Stark
regime limit. Before convolving that layer, it overwrites the same variable
with twice the layer's Doppler width. The next layer uses that new value in
its limit. GoFANT carries the value explicitly in outer-to-inner layer order.
Reusing the original upper-level value for every layer changed the computed
Stark profiles from the second layer onward in both solar reference lines.
The resulting dependency belongs to the pinned implementation. Its physical
intent has yet to be verified.
[PFANT Stark regime formula](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L989-L1004) · [Doppler width assignment](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L1345-L1354) · [Solar hydrogen reference](../reference/hydro2/README.md) · [Validation issue #8](https://github.com/mssr87/gofant/issues/8)

## Prepare hydrogen equilibrium once per atmosphere

PFANT applies the model's alpha enhancement to the loaded abundances in
place each time `hydro2` runs a line. GoFANT applies it to local weights
derived from the original table, so one prepared density profile can serve
multiple lines with the same composition. By default GoFANT uses the
model's metallicity for equilibrium. The SDK's `main.dat` adapter sets
the independent hydro2 metallicity, which callers can also supply
directly for a prepared model.

Each Go line matches its fresh Fortran reference
with alpha enhancement enabled. The second line in a single Fortran process
differs from the fresh run because Fortran applies the adjustment again.
[PFANT abundance preparation](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L692-L734) · [Hydrogen reference](../reference/hydro2/README.md) · [Validation issue #9](https://github.com/mssr87/gofant/issues/9)

## Preserve the preceding-layer helium cutoff in hydro2

PFANT's hydrogen ionization cutoff in `hydro2` checks the helium slot
before updating helium for that layer. GoFANT preserves the dependency
on the preceding layer. The pinned source questions whether the test
should use the current species index. The validation issue tracks the
effect on neutral hydrogen and the line profiles.
[PFANT ionization cutoffs](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L6814-L6850) · [Validation issue #11](https://github.com/mssr87/gofant/issues/11)

## Preserve the hydro2 flux diagnostic quadrature

The 26-point `hydro2` diagnostic samples optical depth 12.0 between
1.8 and 2.2. PFANT's synthesis quadrature uses 2.0 at the corresponding
point. Near the surface the tables also differ at 0.20 and 0.15.
GoFANT preserves both tables in their respective routines. The `hydro2`
table affects its optional flux diagnostic. Hydrogen optical-depth
profiles are computed separately.
[Hydro2 quadrature](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L1880-L1919) · [PFANT synthesis quadrature](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L2131-L2145) · [Validation issue #10](https://github.com/mssr87/gofant/issues/10)

## Write hydrogen profile headers from the atmosphere

GoFANT defaults to the atmosphere's effective temperature, gravity, and
metallicity. Use `pfantio.WriteHydrogenProfileWithParameters` to print
the parameters from `main.dat` as PFANT does. The pinned synthesis reader
uses the header as descriptive text
and reads the layer count, wavelengths, and depths from subsequent records.
[PFANT profile writer](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L650-L661) · [PFANT synthesis reader](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L5089-L5101)

## Report undefined hydrogen impact integration as an error

The pinned Griem impact integral reaches its quadrature loops without a
defined integration count when beta plus gamma reaches 20. GoFANT returns
an error in that branch. It also reports requests outside the free-free
Gaunt table, where PFANT can continue with an undefined table value.
[PFANT impact integral](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/hydro2.f90#L140-L177) · [PFANT continuum table lookup](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L7108-L7165)

## Keep the later value at shared spectrum boundaries

PFANT's spectrum files contain both intervals' values at a shared
wavelength. GoFANT preserves both in the legacy block files. Its
uniform spectrum output and the `nulbad` input reader keep the later
value, following the pinned `nulbad` reader. The solar comparison
observed different values at shared boundaries with hydrogen absorption.
[Multi-interval reference](../reference/pfant/README.md#multi-interval-synthesis)

## Preserve hydrogen profile selection at exact interval starts

When a saved hydrogen profile's first wavelength equals a synthesis
interval's start, PFANT skips that profile for the interval. GoFANT
preserves this rule. A controlled comparison with shifted interval
boundaries can measure how much absorption the equality case omits.
[PFANT profile selection](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfant.f90#L971-L997) · [Validation issue #7](https://github.com/mssr87/gofant/issues/7)

## Report chemical-equilibrium nonconvergence as an error

When the dissociation solver exhausts its iteration budget, PFANT warns
and continues with its last estimate. GoFANT returns an error so the
caller knows the equilibrium failed. A reproducible failure on a realistic
atmosphere would let us measure how much the last estimate changes the
spectrum and evaluate whether a fallback is useful.
[PFANT iteration limit](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/pfantlib.f90#L8065-L8078) · [Synthesis reference](../reference/pfant/README.md#full-atomic-catalog)

## Support resampling without Gaussian broadening

GoFANT treats a zero Gaussian width as an identity kernel. The pinned
`nulbad` formula divides by zero at that width. For positive widths,
GoFANT follows the original Gaussian cutoff and trims the wavelengths
without full kernel support. The writer preserves the two legacy
headers and writes round-trip decimal wavelength and flux values.
[Nulbad primitives](../reference/pfant-numerics/README.md#nulbad-primitives) · [Spectrum post-processing](usage.md#broaden-and-resample-a-pfant-spectrum)
