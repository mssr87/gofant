#!/bin/sh
set -eu

if [ "$#" -gt 1 ]; then
    echo "usage: $0 [path/to/grid.moo]" >&2
    exit 2
fi

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(CDPATH='' cd -- "$here/../.." && pwd -P)
grid=${1:-"$root/grid.moo"}
if [ ! -f "$grid" ]; then
    echo "MARCS grid file not found: $grid" >&2
    exit 1
fi
grid=$(CDPATH='' cd -- "$(dirname -- "$grid")" && pwd -P)/$(basename -- "$grid")
work=$(mktemp -d)
trap 'rm -rf "$work"' 0
image=gofant-pfant-handoff
mkdir "$work/baseline" "$work/hybrid-input" "$work/hybrid-output" "$work/go-spectra" "$work/nulbad-output"

docker build -t "$image" "$here"
docker run --rm --network none --mount "type=bind,source=$grid,target=/input/grid.moo,readonly" \
    "$image" baseline > "$work/baseline.tar"
tar -xf "$work/baseline.tar" -C "$work/baseline"

cd "$root"
GOFANT_PFANT_BASELINE="$work/baseline" GOFANT_PFANT_HANDOFF_GRID="$grid" GOFANT_PFANT_HANDOFF_OUTPUT="$work/hybrid-input" \
    go test -count=1 -v ./pfantio -run '^TestSolarHAlphaHandoffInputs$'
GOFANT_PFANT_BASELINE="$work/baseline" GOFANT_PFANT_GO_INPUT="$work/hybrid-input" GOFANT_PFANT_GO_SPECTRA="$work/go-spectra" \
    go test -count=1 -v ./synthesis -run '^TestSolar(Hydrogen|Atomic|Molecular|MultiInterval|BalmerRange)SpectrumReference$'
GOFANT_PFANT_BASELINE="$work/baseline" go test -count=1 -v ./pfantio -run '^TestNulbadReference$'
cp "$work/baseline/main.dat" "$work/baseline/hmap.dat" "$work/hybrid-input/"
docker run --rm --network none --mount "type=bind,source=$work/hybrid-input,target=/input,readonly" \
    "$image" hybrid > "$work/hybrid.tar"
tar -xf "$work/hybrid.tar" -C "$work/hybrid-output"

for output in flux.spec flux.cont flux.norm; do
    cmp "$work/baseline/$output" "$work/hybrid-output/$output"
    printf '%s matches byte for byte\n' "$output"
done

docker run --rm --network none --mount "type=bind,source=$work/go-spectra,target=/input,readonly" \
    "$image" nulbad-handoff > "$work/nulbad.tar"
tar -xf "$work/nulbad.tar" -C "$work/nulbad-output"
for output in flux.spec.cv flux.cont.cv flux.norm.cv; do
    cmp "$work/baseline/balmer-range/$output" "$work/nulbad-output/$output"
    printf 'nulbad %s matches byte for byte\n' "$output"
done

# The continuum is independent of hydrogen line absorption. Check the
# control and require a real absorption line in the single output interval.
cmp "$work/baseline/flux.cont" "$work/baseline/continuum-only/flux.cont"
cmp "$work/baseline/continuum-only/flux.spec" "$work/baseline/continuum-only/flux.cont"
awk 'NR == 2 {
    if (NF != 1001) exit 1;
    for (i = 1; i <= NF; i++) if ($i != 1) exit 1;
} END { if (NR != 2) exit 1 }' "$work/baseline/continuum-only/flux.norm"
awk 'NR == 2 {
    minimum = 1;
    for (i = 1; i <= NF; i++) if ($i < minimum) minimum = $i;
    if (NF != 1001 || minimum >= .95) exit 1;
    printf "%d wavelength samples, minimum normalized flux %.5f\n", NF, minimum;
} END { if (NR != 2) exit 1 }' "$work/baseline/flux.norm"
