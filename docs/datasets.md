# Dataset provenance

The [dataset manifest](https://data.mssr87.org/gofant/manifest.json) lists
published versions, download URLs, sizes, and SHA-256 checksums.

## MARCS atmosphere grid

`marcs/grid/barbuy-pfant` comes from the grid distributed by Barbuy for
PFANT at `ftp://astroweb.iag.usp.br/barbuy/PFANT/grid.moo`. The hosted
copy contains 520 atmosphere models.

## PFANT hydrogen inputs

`hydrogen/ionization/pfant` and `hydrogen/line-catalog/pfant` are
byte-for-byte copies of the upstream ionization table and line catalog
at PFANT commit `49f397fa38a3e2917e4167a387bb716bd089638d`.
[Original ionization table](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/absoru2.dat) · [Original line catalog](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/hmap.dat) · [Upstream license](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/LICENSE.txt)
