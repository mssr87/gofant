# Dataset provenance

The [dataset manifest](https://data.mssr87.org/gofant/manifest.json) lists
published versions, download URLs, sizes, and SHA-256 checksums.

## MARCS atmosphere grids

`marcs/grid/barbuy-pfant` comes from the grid distributed by Barbuy for
PFANT at `ftp://astroweb.iag.usp.br/barbuy/PFANT/grid.moo`. The hosted
copy contains 520 atmosphere models.

The grid version's `header_index` manifest entry describes its optional
companion file. The index contains the existing model headers and is
bound to the published grid's size and ETag. GoFANT can use it to open a
remote grid faster. The standard reader works with `grid.moo` alone.
[SDK usage](usage.md#load-from-another-source)

`marcs/grid/pfant` mirrors PFANT's bundled 525-model
`grid.mod` at the pinned revision. Use this 616 KiB, models-only grid
for atmosphere interpolation or hydrogen profiles. The hydro2 reference
harness extracts its fixed solar and metal-poor models from the same
file. Use `grid.moo` for synthesis that needs the MARCS opacity tables.
[Bundled grid provenance](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/README.md) · [MARCS model reference](https://marcs.astro.uu.se/GEEJNP08.pdf)

## PFANT hydrogen inputs

`hydrogen/ionization/pfant` and `hydrogen/line-catalog/pfant` are
byte-for-byte copies of the upstream ionization table and line catalog
at PFANT commit `49f397fa38a3e2917e4167a387bb716bd089638d`.
[Original ionization table](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/absoru2.dat) · [Original line catalog](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/hmap.dat) · [Upstream license](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/LICENSE.txt)

## PFANT atomic synthesis inputs

The shared partition table and the matching Asplund 2009 solar abundance
and dissociation tables are exact copies from the same pinned PFANT
revision. Use the two solar composition tables together.
[Shared input provenance](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/README.md) · [Solar composition provenance](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/sun-asplund-2009/README.md) · [Upstream PFANT license](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/LICENSE.txt)

`atomic/line-catalog/pfant` mirrors the unchanged PFANT `atoms.dat`
from the same revision. PFANT identifies this catalog as a conversion
from the Vienna Atomic Line Database (VALD3). The SHA-256 checksum in
the manifest matches the value used by the reference harness.
[Pinned atomic catalog](https://raw.githubusercontent.com/trevisanj/PFANT/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/atoms.dat) · [PFANT catalog provenance](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/README.md) · [VALD citation guidance](https://www.astro.uu.se/valdwiki/Acknowledgement)

## PFANT molecular line catalog

`molecular/line-catalog/pfant` mirrors PFANT's `molecules.dat` from the
same pinned revision. PFANT cites Coelho et al. (2005) for the catalog and
credits Masseron for the updated NH lines. The mirror preserves the
wavelength entries as published by PFANT.
[PFANT catalog provenance](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/README.md) · [Coelho et al. (2005)](https://doi.org/10.1051/0004-6361:20053511) · [Upstream PFANT license](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/LICENSE.txt)

## Example runs

The Sun (Asplund 2009) and Arcturus examples use the original PFANT
`main.dat` run settings and their matching abundance and dissociation
tables. PFANT credits Paula Coelho for its Arcturus data.
[Solar example source](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d/data/sun-asplund-2009) · [Arcturus example source](https://github.com/trevisanj/PFANT/tree/49f397fa38a3e2917e4167a387bb716bd089638d/data/arcturus)

For each example version, the manifest's `inputs` map pins the
shared grid, line catalogs, and tables alongside the star's composition
tables. Every listed input has a versioned R2 download and checksum.
