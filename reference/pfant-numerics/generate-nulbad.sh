#!/bin/sh
set -eu

case "${1-}" in
    ''|--check) ;;
    *) echo "usage: $0 [--check]" >&2; exit 2 ;;
esac

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
fixture="$here/../../internal/numerics/testdata/pfant-nulbad.json"
image=gofant-pfant-nulbad-numerics
docker build -t "$image" -f "$here/Dockerfile.nulbad" "$here"
tmp=$(mktemp "$fixture.XXXXXX")
trap 'rm -f "$tmp"' 0
docker run --rm --network none "$image" > "$tmp"

if [ "${1-}" = --check ]; then
    cmp "$fixture" "$tmp"
else
    chmod 644 "$tmp"
    mv "$tmp" "$fixture"
fi
