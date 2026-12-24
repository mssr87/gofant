#!/bin/sh
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(CDPATH='' cd -- "$here/../.." && pwd -P)
work=$(mktemp -d)
trap 'rm -rf "$work"' 0
image=gofant-innewmarcs-reference

curl -fsSL 'https://raw.githubusercontent.com/trevisanj/PFANT/49f397fa38a3e2917e4167a387bb716bd089638d/data/common/grid.mod' -o "$work/grid.mod"
(cd "$work" && echo 'fdf847c49171bd63b9a622b348771ca82923f271d59b2b785332d1d5816ab3fe  grid.mod' | shasum -a 256 -c -)

docker build -t "$image" "$here"
docker run --rm --network none --mount "type=bind,source=$work/grid.mod,target=/input/grid.mod,readonly" \
    "$image" bundled > "$work/fixtures.tar"
mkdir "$work/reference"
tar -xf "$work/fixtures.tar" -C "$work/reference"
cd "$root"
GOFANT_BUNDLED_REFERENCE="$work/reference" go test -count=1 -v ./internal/pfantio -run '^TestInnewmarcsBundledReference$'
