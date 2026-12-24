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
image=gofant-innewmarcs-reference

docker build -t "$image" "$here"
docker run --rm --network none --mount "type=bind,source=$grid,target=/input/grid.moo,readonly" \
    "$image" local > "$work/fixtures.tar"
docker run --rm --network none --mount "type=bind,source=$grid,target=/input/grid.moo,readonly" \
    "$image" opacity > "$work/opacity.tar"
mkdir "$work/models" "$work/opacity"
tar -xf "$work/fixtures.tar" -C "$work/models"
tar -xf "$work/opacity.tar" -C "$work/opacity"
cd "$root"
GOFANT_LOCAL_REFERENCE="$work/models" GOFANT_LOCAL_OPACITY_REFERENCE="$work/opacity" GOFANT_LOCAL_MOO="$grid" \
    go test -count=1 -v ./internal/pfantio -run '^TestInnewmarcsLocal'
