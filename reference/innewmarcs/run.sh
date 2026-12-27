#!/bin/sh
set -eu

mode=${1-}
work=$(mktemp -d)
trap 'rm -rf "$work"' 0
cd "$work"

run_case() {
    name=$1
    teff=$2
    gravity=$3
    metallicity=$4
    mkdir "$name"
    cd "$name"
    cat > main.dat <<EOF
Synthetic grid
F 0.02 1 1 0.1
1
$teff $gravity $metallicity 0.08 0
F 1
$metallicity
0
flux
5000 5001 1
EOF
    allow=F
    if [ "$name" = outside ]; then
        status=0
        /reference/innewmarcs --opa F --asc F --explain T --allow F --fn_modgrid ../grid.mod > reject.log 2>&1 || status=$?
        if [ "$status" -eq 0 ] || [ -e modeles.mod ] || ! grep -Fq "Use '--allow T' option to bypass this" reject.log; then
            cat reject.log >&2
            return 1
        fi
        printf '%s\n' "$status" > reject-status.txt
        allow=T
    fi
    if [ "$mode" = opacity ]; then
        set -- --opa T --fn_moo /input/grid.moo --fn_opa modeles.opa
    else
        set -- --opa F --fn_modgrid ../grid.mod
    fi
    asc=F
    if [ "$mode" = local ]; then asc=T; fi
    /reference/innewmarcs "$@" --asc "$asc" --explain T --allow "$allow" > run.log 2>&1 || {
        cat run.log >&2
        return 1
    }
    if [ ! -s modeles.mod ] || [ ! -s innewmarcs_explain.txt ]; then
        cat run.log >&2
        return 1
    fi
    if [ "$mode" = opacity ] && [ ! -s modeles.opa ]; then
        cat run.log >&2
        return 1
    fi
    if [ "$allow" = T ] && ! grep -Fq 'is outside interval' run.log; then
        cat run.log >&2
        return 1
    fi
    cd ..
}

if [ "$mode" = opacity ]; then
    run_case solar 5777 4.44 0
    run_case off-grid 5625 2.75 -0.25
    tar --mtime=@0 -cf - solar/main.dat solar/modeles.mod solar/modeles.opa solar/innewmarcs_explain.txt \
        off-grid/main.dat off-grid/modeles.mod off-grid/modeles.opa off-grid/innewmarcs_explain.txt
    exit
fi

if [ "$mode" = local ]; then
    /reference/make_grid /input/grid.moo
    run_case solar 5777 4.44 0
    run_case off-grid 5625 2.75 -0.25
    tar --mtime=@0 -cf - grid.mod solar/main.dat solar/modeles.mod solar/modeles.asc solar/innewmarcs_explain.txt \
        off-grid/main.dat off-grid/modeles.mod off-grid/modeles.asc off-grid/innewmarcs_explain.txt
    exit
fi

if [ "$mode" = bundled ]; then
    cp /input/grid.mod grid.mod
    run_case legacy-rounding 4250 1.75 -2.0
    tar --mtime=@0 -cf - grid.mod legacy-rounding/main.dat legacy-rounding/modeles.mod \
        legacy-rounding/innewmarcs_explain.txt
    exit
fi

/reference/make_grid
run_case exact 4200 2.5 0
run_case off-grid 4700 3.25 -0.35
run_case outside 4700 2.625 -0.35
tar --mtime=@0 -cf - grid.mod exact/main.dat exact/modeles.mod exact/innewmarcs_explain.txt \
    off-grid/main.dat off-grid/modeles.mod off-grid/innewmarcs_explain.txt \
    outside/main.dat outside/modeles.mod outside/innewmarcs_explain.txt outside/reject-status.txt
