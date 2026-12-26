#!/bin/sh
set -eu

if [ "${1-}" != container ]; then
    mode=stages
    case "${1-}" in
        --parallel) mode=parallel; shift ;;
        --batch) mode=batch; shift ;;
        --nulbad) mode=nulbad; shift ;;
    esac
    if [ "$#" -gt 1 ]; then
        echo "usage: $0 [--parallel | --batch | --nulbad] [path/to/grid.moo]" >&2
        exit 2
    fi
    here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
    root=$(CDPATH='' cd -- "$here/../../.." && pwd -P)
    grid=${1:-"$root/grid.moo"}
    test -f "$grid" || { echo "MARCS grid file not found: $grid" >&2; exit 1; }
    grid=$(CDPATH='' cd -- "$(dirname -- "$grid")" && pwd -P)/$(basename -- "$grid")
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    image=gofant-pfant-handoff
    docker build -t "$image" "$here/.." >&2
    arch=$(docker image inspect --format '{{.Architecture}}' "$image")
    cd "$root"
    GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -o "$work/driver" "$here/main.go"
    docker run --rm --network none \
        --mount "type=bind,source=$grid,target=/input/grid.moo,readonly" \
        --mount "type=bind,source=$work/driver,target=/input/driver,readonly" \
        --mount "type=bind,source=$here/compare.sh,target=/input/compare.sh,readonly" \
        --mount "type=bind,source=$here/parallel.sh,target=/input/parallel.sh,readonly" \
        --mount "type=bind,source=$here/batch.sh,target=/input/batch.sh,readonly" \
        --mount "type=bind,source=$here/nulbad.sh,target=/input/nulbad.sh,readonly" \
        --entrypoint sh "$image" /input/compare.sh container "$mode"
    exit
fi

mode=$2
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
cp /input/grid.moo .
mkdir fortran go
gfortran-12 -std=legacy -O2 -ffp-contract=off -fconvert=little-endian -c /reference/pfantlib.f90
for command in innewmarcs hydro2 pfant nulbad; do
    gfortran-12 -std=legacy -O2 -ffp-contract=off -fconvert=little-endian \
        "/reference/$command.f90" pfantlib.o -o "$command"
done
for directory in fortran go; do
    ln -s "$work/grid.moo" "$directory/grid.moo"
    for name in absoru2.dat partit.dat atoms.dat molecules.dat; do
        ln -s "/reference/$name" "$directory/$name"
    done
    for name in abonds.dat dissoc.dat; do
        ln -s "/reference/arcturus/$name" "$directory/$name"
    done
    awk '$1 == "Halpha" { print; found++ } END { if (found != 1) exit 1 }' /reference/hmap.dat > "$directory/hmap.dat"
done

cat > "$work/pipeline.sh" <<'PIPELINE'
set -eu
"$1/innewmarcs" --opa T --asc F --fn_moo grid.moo
"$1/hydro2"
"$1/pfant" --opa T --abs F --sca T --absoru T --no_atoms F --no_molecules F --no_h F
PIPELINE

run_pfant() (
    cd "$work/fortran"
    case "$phase" in
        innewmarcs) set -- "$work/innewmarcs" --opa T --asc F --fn_moo grid.moo ;;
        hydro2) set -- "$work/hydro2" ;;
        pfant) set -- "$work/pfant" --opa T --abs F --sca T --absoru T --no_atoms F --no_molecules F --no_h F ;;
        atmosphere-batch)
            set -- sh -ec 'for target in targets/*; do (cd "$target" && "$1/innewmarcs" --opa T --asc F --fn_moo ../../grid.moo); done' sh "$work"
            ;;
        pipeline-batch)
            set -- sh -ec 'for target in targets/*; do (cd "$target" && sh "$1/pipeline.sh" "$1"); done' sh "$work"
            ;;
        pipeline) set -- sh "$work/pipeline.sh" "$work" ;;
    esac
    /input/driver measure "$window,$phase,pfant,1" "$@"
)

run_gofant() (
    cd "$work/go"
    GOMAXPROCS=$1 /input/driver measure "$window,$phase,gofant,$1" /input/driver "$phase" "$1" "$width"
)

compare_files() {
    for output do
        cmp "$work/fortran/$output" "$work/go/$output"
    done
}

case "$mode" in
    parallel) . /input/parallel.sh; exit ;;
    batch) . /input/batch.sh; exit ;;
    nulbad) . /input/nulbad.sh; exit ;;
esac

printf 'window,phase,engine,workers,seconds,peak_rss_kib\n'
for window in 6550-6570 6500-6600; do
    case "$window" in
        6550-6570) start=6550; end=6570; width=8; phases='innewmarcs hydro2 pfant pipeline' ;;
        6500-6600) start=6500; end=6600; width=10; phases='pfant pipeline' ;;
    esac
    sed "\$c $start.0 $end.0 $width.0" /reference/arcturus/main.dat > "$work/fortran/main.dat"
    cp "$work/fortran/main.dat" "$work/go/main.dat"
    phase=pipeline
    run_pfant > /dev/null
    run_gofant 1 > /dev/null
    compare_files modeles.mod modeles.opa Halpha flux.spec flux.cont flux.norm

    for phase in $phases; do
        case "$phase" in
            pfant|pipeline) parallel=yes ;;
            *) parallel=no ;;
        esac
        for i in 1 2 3 4 5; do
            if [ "$((i % 2))" = 1 ]; then
                run_pfant
                run_gofant 1
            else
                run_gofant 1
                run_pfant
            fi
            if [ "$parallel" = yes ]; then
                run_gofant 4
            fi
            case "$phase" in
                innewmarcs) compare_files modeles.mod modeles.opa ;;
                hydro2) compare_files Halpha ;;
                pfant) compare_files flux.spec flux.cont flux.norm ;;
                pipeline) compare_files modeles.mod modeles.opa Halpha flux.spec flux.cont flux.norm ;;
            esac
        done
    done
done
