#!/bin/sh
set -eu

if [ "$#" -gt 1 ]; then
    echo "usage: $0 [path/to/grid.moo]" >&2
    exit 2
fi

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(CDPATH='' cd -- "$here/../.." && pwd -P)
grid=$root/grid.moo
if [ "$#" -eq 1 ]; then grid=$1; fi
if [ ! -f "$grid" ]; then
    echo "MARCS grid file not found: $grid" >&2
    exit 1
fi
grid=$(CDPATH='' cd -- "$(dirname -- "$grid")" && pwd -P)/$(basename -- "$grid")
work=$(mktemp -d)
trap 'rm -rf "$work"' 0
image=gofant-pfant-handoff
mkdir "$work/baseline" "$work/go-input"

docker build -t "$image" "$here"
docker run --rm --network none --mount "type=bind,source=$grid,target=/input/grid.moo,readonly" \
    "$image" arcturus > "$work/baseline.tar"
tar -xf "$work/baseline.tar" -C "$work/baseline"

cd "$root"
GOFANT_PFANT_ARCTURUS="$work/baseline" GOFANT_PFANT_HANDOFF_GRID="$grid" GOFANT_PFANT_HANDOFF_OUTPUT="$work/go-input" \
    go test -count=1 -v ./pfantio -run '^TestArcturusHAlphaHandoffInputs$'
GOFANT_PFANT_ARCTURUS="$work/baseline" GOFANT_PFANT_GO_INPUT="$work/go-input" \
    go test -count=1 -v ./synthesis -run '^TestArcturus(Spectrum|ContinuumModes|AutoDissociation)Reference$'
GOFANT_PFANT_ARCTURUS="$work/baseline" go test -count=1 -v . -run '^TestArcturusPreparedReference$'
