# Solar continuum and line synthesis references

Run the Go synthesis and hybrid comparisons from the repository root with the local MARCS
opacity grid. Omit the argument to use the repository-root `grid.moo`.

```sh
sh reference/pfant/check-handoff.sh /path/to/grid.moo
```

The Docker image compiles `innewmarcs`, `hydro2`, `pfant`, and `nulbad` from the
pinned PFANT commit with gfortran 12. It verifies the source and small
input files against SHA-256 hashes. The calculation uses solar Asplund
2009 abundances, the H-alpha row from the pinned hydrogen catalog, and
PFANT's default continuum settings: its own absorption calculation plus
MARCS scattering. Atomic and molecular line absorption are disabled to
isolate the hydrogen handoff.
[Pinned PFANT source](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d)

- The control run prepares `modeles.mod`, `modeles.opa`, and `Halpha`
  with Fortran and hands them to the pinned `pfant` executable.
- The hybrid run prepares the same files with GoFANT and hands them to
  the same `pfant` executable. Go calculates the hydrogen profile from
  its serialized atmosphere to preserve the legacy binary32 handoff.
- A continuum-only run with the same atmosphere checks that the
  hydrogen-free normalized spectrum is unity.

Both preparation paths produced byte-identical input files. The control
and hybrid spectra also matched byte for byte in `flux.spec`, `flux.cont`,
and `flux.norm`. The solar window covers 6550–6570 Å at 0.02 Å spacing
and contains 1,001 samples. Its minimum normalized flux is 0.27389.

## Go continuum and H-alpha calculation

A second build of the pinned `pfant` program logs values in `selekfh`
after it computes flux. The harness checks that all three printed files
from this build match the uninstrumented H-alpha run byte for byte. It
also checks that adding H-alpha leaves the printed continuum identical
to the continuum-only control.

Go synthesis reads the Go-generated `modeles.mod`, `modeles.opa`, and
`Halpha` files from the hybrid handoff. These files preserve the binary32
model values, rounded pressures and continuum opacities, and rounded
wavelengths and depths that PFANT sees. The library also accepts inputs
directly in memory. Using unrounded upstream values can change the
comparison slightly.

The trace checks the continuum opacity and source, resampled hydrogen
optical depth at every layer, hydrogen integration bounds, and emergent
flux. For this disk-center case, all resampled hydrogen depths matched
exactly. The largest relative differences were 4.84 × 10⁻¹⁶ for raw
continuum flux, 4.27 × 10⁻¹⁶ for raw line flux, and 7.74 × 10⁻¹⁶ for raw
normalized flux. All 1,001 values in each spectrum matched at PFANT's
printed precision. The extra calculation sample sets the interpolation
endpoint and is omitted from the output.

This case covers one hydrogen profile in a single interval. The
calculation reflects the one-sided profile around its first wavelength
and retains PFANT's integration bounds from the deepest atmospheric
layer. Use `synthesis.CalculateHydrogenSpectrum` for one profile or
`SpectrumOptions.HydrogenProfiles` with the general synthesis functions
for several profiles.

## Go atomic line calculation

The container verifies the SHA-256 of the pinned atomic catalog and
extracts its neutral iron transition at 6556.787 Å. Only the record's
end-of-file flag is changed so PFANT can read the one-line catalog. Both
engines use the pinned solar abundances and partition table. The harness
runs the line alone and with H-alpha over the same solar window.

The trace compares absorbing populations, Doppler widths, damping,
atomic opacity at each layer and wavelength, and final spectra. In both
runs, all 1,001 values in each of `flux.spec`, `flux.cont`, and
`flux.norm` matched at printed precision. The largest relative error
was 4.54 × 10⁻¹⁴ for atomic opacity and 5.34 × 10⁻¹⁶ for raw line flux.
The Doppler widths matched exactly.

GoFANT accepts multiple transitions in catalog order. It applies PFANT's
per-line wing cutoff and sums their opacities before flux integration.
The numerical fixture covers all regions of PFANT's atomic Voigt
approximation, and a synthetic test checks blending.

The reference also runs a real four-line blend with H-alpha enabled.
In pinned catalog order, the lines are Fe I at 6556.787 Å,
Cr II at 6556.946 Å, Ti I at 6549.896 Å, and Si I at 6556.830 Å.
Fe I, Cr II, and Si I overlap inside the window. The Ti I line is
centered below 6550 Å and contributes through its wing at the first
sample. The harness checks the selected catalog order, per-line
preparation, and summed opacity. The blend matched all 1,001 values in
each printed spectrum, with maximum relative differences of
4.50 × 10⁻¹⁴ in atomic opacity and 4.27 × 10⁻¹⁶ in raw line flux.

## Full atomic catalog

The harness supplies the complete pinned catalog of 289,602 transitions
to both engines. It uses the solar `dissoc.dat` to compare the neutral
hydrogen, carbon, and oxygen partial pressures at all 56 atmosphere
layers. Hydrogen pressures matched exactly. The maximum relative
differences were 3.01 × 10⁻¹⁶ for carbon and 1.86 × 10⁻¹⁶ for oxygen.

- The 6550–6570 Å window selected 776 transitions, including carbon,
  with H-alpha enabled. All 1,001 printed values in each spectrum
  matched. The maximum relative difference in raw line flux was
  5.06 × 10⁻¹⁶.
- The 6453–6455 Å window selected 124 transitions, including oxygen.
  All 101 printed values in each spectrum matched. The maximum
  relative difference in raw line flux was 3.27 × 10⁻¹⁶.

The Go solver carries the partial pressures from each layer into the
next, as PFANT does. It reports a convergence error where PFANT logs a
warning and uses the last iterate. GoFANT reads an explicit dissociation
table for this calculation. The comparison uses chemical equilibrium to
calculate atomic absorption from carbon and oxygen. Molecular absorption
is disabled in both reference runs.

## MgH molecular absorption

The container checks the pinned molecular catalog and extracts the first
MgH vibrational band. The extraction retains all 259 rotational lines
and the original band coefficients, and adjusts the header and end flag
to make a single-band PFANT input file. The solar 5177–5179 Å interval
selects six of those lines. The harness runs MgH alone and with the full
atomic catalog. Instrumented and uninstrumented PFANT spectrum files
match byte for byte.

GoFANT matches all 101 printed samples in each continuum, line, and
normalized spectrum in both runs. Molecular line strengths agree
exactly, and the largest relative differences are 8.71 × 10⁻¹⁶ in
molecular opacity and 7.14 × 10⁻¹⁶ in raw line flux. The blended run
covers 71 samples with overlapping atomic and MgH absorption. The
comparison uses GoFANT-generated atmosphere and opacity files from the
same solar model.

## Full molecular catalog

The harness also supplies the complete pinned `molecules.dat` to
both engines. It contains 1,430,889 transitions in 1,060 bands and 21
electronic systems. The comparison checks the selected wavelength,
electronic system, and band in catalog order, then compares line
strength, population at every atmospheric layer, summed molecular
opacity, and the three emergent spectra.

| Solar window (Å) | Molecular lines selected | Distinct molecules | Samples per printed spectrum |
| --- | ---: | ---: | ---: |
| 4299–4301 | 367 | 6 | 101 |
| 5177–5179 | 485 | 6 | 101 |
| 6561–6564 | 706 | 4 | 151 |
| 7053–7055 | 446 | 2 | 101 |

The runs include atomic absorption. The 6561–6564 Å case also includes
H-alpha absorption, so all three line sources overlap at every
published sample in that window. The windows exercise molecules such
as CH, carbon-13 CH, CN, MgH, and TiO. Every printed value in
`flux.spec`, `flux.cont`, and `flux.norm` matched. The maximum relative
differences across these windows were 4.84 × 10⁻¹⁵ in summed molecular
opacity and 8.26 × 10⁻¹⁶ in raw line flux. This comparison used one
solar atmosphere and one final interval per run.

## Multi-interval synthesis

The solar comparison synthesizes 6558–6569 Å at 0.02 Å spacing with
the full atomic and molecular catalogs and H-alpha. The interval width
is 4 Å, so the final interval is shorter. The comparison verifies the
three raw calculation blocks, their two shared boundary wavelengths,
and all 553 values in each printed PFANT spectrum. The final guard
sample appears in the trace and is omitted from the output.

Contrary to the equality described in PFANT's interval loop comment,
the two printed samples at a shared wavelength can differ. In this run
the previous interval skips hydrogen absorption at its last sample,
while the next interval applies it at its first. The normalized flux
drops by about 0.354 at 6562 Å and 0.152 at 6566 Å when choosing the
later interval. GoFANT keeps that later sample, following the pinned
`nulbad` reader, and returns 551 unique wavelengths. The maximum
relative flux difference across the comparison was 6.76 × 10⁻¹⁶.
[Pinned spectrum reader](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/nulbad.f90#L139-L192)

## Multiple Balmer lines and legacy spectrum output

The wider solar comparison uses H-delta and H-gamma profiles from
pinned hydro2 across 4094–4349 Å. PFANT and GoFANT synthesize four
blocks at 0.1 Å spacing with continuum and hydrogen absorption. GoFANT
writes original block boundaries, the legacy headers, and the three
flux columns at PFANT's output precision. Each of the 2,554-value
`flux.spec`, `flux.cont`, and `flux.norm` files matches byte for byte.
The largest relative difference in the raw flux comparison was
8.42 × 10⁻¹⁶.

The harness also runs pinned `nulbad` on all three GoFANT files, changing
the sampling to 0.2 Å and applying a Gaussian with 0.3 Å FWHM. It
compares the resulting files with the same processing on PFANT's
original files. A synthetic unit test covers two profiles whose
wings overlap and verifies that their optical depths add before
flux integration.

The same harness compares the GoFANT post-processing API with pinned
`nulbad`. It checks all three flux files after resampling and broadening,
the normalized spectrum at its original step, and absolute flux with
`--flam T`. Both legacy headers and every parsed wavelength and flux
value matched exactly in all five cases. Go writes the data columns
as round-trip decimals.

## Arcturus synthesis

Run the non-solar comparison with the same local MARCS grid.

```sh
sh reference/pfant/check-arcturus.sh /path/to/grid.moo
```

The harness uses the pinned Arcturus `main.dat`, `abonds.dat`, and
`dissoc.dat` at 4,275 K, log g = 1.55, and [Fe/H] = −0.54. It checks
that GoFANT produces byte-identical `modeles.mod`, `modeles.opa`, and
`Halpha`, then uses those inputs for synthesis with the full atomic
and molecular catalogs and disk-integrated flux.

| Window (Å) | Absorption sources | Intervals | Printed samples per file |
| --- | --- | ---: | ---: |
| 6059–6065 | Atomic and molecular | 1 | 301 |
| 6550–6570 | Atomic, molecular, and H-alpha | 3 | 1,003 |

Both windows matched all three legacy spectrum files byte for byte.
The largest relative differences in the raw flux comparison were
8.67 × 10⁻¹⁶ and 8.03 × 10⁻¹⁶, respectively.
[Pinned Arcturus inputs](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d/data/arcturus)

The harness also checks all seven nonempty continuum opacity
combinations with absorption lines disabled. It uses 2000–2002 Å for
MARCS scattering alone and 6059–6065 Å for the other combinations.
[Continuum opacity results](../../docs/pfant-comparisons.md#continuum-opacity-modes)

For automatic dissociation it runs 5155–5200 Å with no `dissoc.dat` and
the full atomic and molecular catalogs. The Go test checks the generated
audit file byte for byte against PFANT's `auto-dissoc.dat` and compares all three
printed spectra. [Automatic dissociation results](../../docs/pfant-comparisons.md#automatic-dissociation-table)

The same window also checks a `mollist.dat` run with the full molecular
catalog followed by a separate MgH catalog. The files match byte for
byte with both catalogs loaded in list order.

An atomic-only run at the same wavelengths checks `--zinf 0.01`.
All three files match with the override below the catalog minimum.

The saved-atmosphere case uses 6559–6565 Å and changes `main.dat`'s
hydrogen metallicity to −1.70 dex while keeping the existing model.
The saved case uses a compact `2*1.0` sampling entry. GoFANT compares
the regenerated H-alpha profile, final `progress.txt`, and all three spectra
resumed from the saved Fortran files. The harness also compares both
`convmol` output formats at 5155–5160 Å with the full molecular catalog.
All seven files match byte for byte.

The harness requires Docker and a local MARCS grid. The grid mount is
read-only and generated spectra stay in temporary directories. Normal Go
tests run without either dependency.
