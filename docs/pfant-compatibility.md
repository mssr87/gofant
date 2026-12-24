# PFANT compatibility decisions

These decisions use PFANT commit `49f397fa38a3e2917e4167a387bb716bd089638d` as
the reference. The [reference tests](../reference/innewmarcs/README.md) record
the fixtures and observed outputs.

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
