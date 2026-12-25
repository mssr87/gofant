#!/bin/sh
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(CDPATH='' cd -- "$here/../.." && pwd -P)
work=$(mktemp -d)
trap 'rm -rf "$work"' 0
image=gofant-hydro2-reference

docker build -t "$image" "$here"
docker run --rm --network none "$image" > "$work/solar.tar"
tar -xf "$work/solar.tar" -C "$work"
cd "$root"
GOFANT_HYDRO2_REFERENCE="$work" go test -count=1 -v ./hydrogen -run '^TestHydrogenReference$'
