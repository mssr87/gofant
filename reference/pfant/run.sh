#!/bin/sh
set -eu

work=$(mktemp -d)
trap 'rm -rf "$work"' 0
cd "$work"
cp /reference/abonds.dat /reference/absoru2.dat /reference/dissoc.dat /reference/partit.dat .
run() {
    log=$1
    shift
    "$@" > "$log" 2>&1 || {
        cat "$log" >&2
        return 1
    }
}
synthesize() {
    run pfant.log /reference/pfant --opa T --abs F --sca T --absoru T --no_atoms T --no_molecules T "$@"
    for output in flux.spec flux.cont flux.norm; do
        test -s "$output"
    done
}

broaden() {
    input=$1
    output=$2
    run nulbad.log /reference/nulbad --fn_flux "$input" --fn_cv "$output" --fwhm 0.3 --pat 0.2
    test -s "$output"
}

case "${1-}" in
    baseline)
        cat > main.dat <<'MAIN'
Sun
F 0.02 1 1 0.1
1
5777 4.44 0 0.08 0
T 1
0
0
flux
6550 6570 20
MAIN
        awk '$1 == "Halpha" { print; found++ } END { if (found != 1) exit 1 }' /reference/hmap.dat > hmap.dat
        run innewmarcs.log /reference/innewmarcs --opa T --asc F --fn_moo /input/grid.moo
        test -s modeles.mod && test -s modeles.opa
        run hydro2.log /reference/hydro2
        test -s Halpha
        synthesize --no_h T
        mkdir continuum-only
        mv flux.spec flux.cont flux.norm continuum-only/
        synthesize --no_h F
        mkdir hydrogen-on
        mv flux.spec flux.cont flux.norm hydrogen-on/
        run traced.log /reference/traced --opa T --abs F --sca T --absoru T --no_atoms T --no_molecules T --no_h F
        for output in flux.spec flux.cont flux.norm; do
            cmp "$output" "hydrogen-on/$output"
        done
        cmp flux.cont continuum-only/flux.cont
        mv continuum.trace hydrogen.trace hydrogen-on/
        cp /reference/atomic-line.dat /reference/atomic-blend.dat /reference/atoms.dat .
        sed '$c 6453 6455 2' main.dat > oxygen-main.dat
        for mode in atomic-only atomic-hydrogen atomic-blend atomic-full oxygen-full; do
            no_h=F
            catalog=atomic-line.dat
            main=main.dat
            case "$mode" in
                atomic-only) no_h=T ;;
                atomic-blend) catalog=atomic-blend.dat ;;
                atomic-full) catalog=atoms.dat ;;
                oxygen-full) catalog=atoms.dat; main=oxygen-main.dat; no_h=T ;;
            esac
            mkdir "$mode"
            run "$mode.log" /reference/pfant --opa T --abs F --sca T --absoru T --no_atoms F --no_molecules T \
                --fn_atoms "$catalog" --fn_main "$main" --no_h "$no_h"
            mv flux.spec flux.cont flux.norm "$mode/"
            run "traced-$mode.log" /reference/traced --opa T --abs F --sca T --absoru T --no_atoms F --no_molecules T \
                --fn_atoms "$catalog" --fn_main "$main" --no_h "$no_h"
            for output in flux.spec flux.cont flux.norm; do
                cmp "$output" "$mode/$output"
            done
            mv atomic.trace "$mode/"
            rm flux.spec flux.cont flux.norm continuum.trace hydrogen.trace
        done
        cp /reference/MgH.dat /reference/molecules.dat .
        for mode in molecular-only molecular-atomic molecular-blue molecular-green molecular-halpha molecular-red; do
            no_atoms=F
            no_h=T
            catalog=molecules.dat
            case "$mode" in
                molecular-only)  window='5177 5179 2'; catalog=MgH.dat; no_atoms=T ;;
                molecular-atomic) window='5177 5179 2'; catalog=MgH.dat ;;
                molecular-blue)   window='4299 4301 2' ;;
                molecular-green)  window='5177 5179 2' ;;
                molecular-halpha) window='6561 6564 3'; no_h=F ;;
                molecular-red)    window='7053 7055 2' ;;
            esac
            sed '$d' main.dat > molecular-main.dat
            printf '%s\n' "$window" >> molecular-main.dat
            mkdir "$mode"
            set -- --opa T --abs F --sca T --absoru T --no_atoms "$no_atoms" --no_molecules F \
                --fn_atoms atoms.dat --fn_molecules "$catalog" --fn_main molecular-main.dat --no_h "$no_h"
            run "$mode.log" /reference/pfant "$@"
            mv flux.spec flux.cont flux.norm "$mode/"
            run "traced-$mode.log" /reference/traced "$@"
            for output in flux.spec flux.cont flux.norm; do
                cmp "$output" "$mode/$output"
            done
            mv molecular.trace "$mode/"
            rm -f flux.spec flux.cont flux.norm continuum.trace hydrogen.trace atomic.trace
        done
        mkdir multi-interval
        sed '$c 6558 6569 4' main.dat > multi-interval/main.dat
        set -- --opa T --abs F --sca T --absoru T --no_atoms F --no_molecules F --no_h F \
            --fn_atoms atoms.dat --fn_molecules molecules.dat --fn_main multi-interval/main.dat
        run multi-interval.log /reference/pfant "$@"
        mv flux.spec flux.cont flux.norm multi-interval/
        run traced-multi-interval.log /reference/traced "$@"
        for output in flux.spec flux.cont flux.norm; do
            cmp "$output" "multi-interval/$output"
        done
        mv blocks.trace multi-interval/
        rm -f flux.spec flux.cont flux.norm continuum.trace hydrogen.trace atomic.trace molecular.trace
        mkdir balmer-range
        sed -e '2c F 0.10 1 1 0.1' -e '$c 4094 4349 80' main.dat > balmer-range/main.dat
        awk '$1 == "Hdelta" || $1 == "Hgamma" { print; found++ } END { if (found != 2) exit 1 }' \
            /reference/hmap.dat > balmer-range/hmap.dat
        run balmer-hydro2.log /reference/hydro2 --fn_main balmer-range/main.dat --fn_hmap balmer-range/hmap.dat
        mv Hdelta Hgamma balmer-range/
        (
            cd balmer-range
            cp ../modeles.mod ../modeles.opa ../absoru2.dat ../abonds.dat ../dissoc.dat ../partit.dat .
            set -- --opa T --abs F --sca T --absoru T --no_atoms T --no_molecules T --no_h F
            run balmer.log /reference/pfant "$@"
            for output in flux.spec flux.cont flux.norm; do
                mv "$output" "$output.original"
            done
            run balmer-traced.log /reference/traced "$@"
            for output in flux.spec flux.cont flux.norm; do
                cmp "$output" "$output.original"
                rm "$output.original"
                broaden "$output" "$output.cv"
            done
            run nulbad-same-step.log /reference/nulbad --fn_flux flux.norm --fn_cv flux.norm.same.cv --fwhm 0.3
            run nulbad-flambda.log /reference/nulbad --fn_flux flux.spec --fn_cv flux.spec.flam.cv --fwhm 0.3 --pat 0.2 --flam T
            rm modeles.mod modeles.opa absoru2.dat abonds.dat dissoc.dat partit.dat *.log \
                continuum.trace hydrogen.trace
        )
        mv hydrogen-on/flux.* hydrogen-on/*.trace .
        tar --mtime=@0 -cf - main.dat hmap.dat absoru2.dat modeles.mod modeles.opa Halpha abonds.dat partit.dat dissoc.dat atomic-line.dat atomic-blend.dat atoms.dat \
            flux.spec flux.cont flux.norm continuum.trace hydrogen.trace MgH.dat molecules.dat \
            continuum-only/flux.spec continuum-only/flux.cont continuum-only/flux.norm atomic-only atomic-hydrogen atomic-blend atomic-full oxygen-full \
            molecular-only molecular-atomic molecular-blue molecular-green molecular-halpha molecular-red multi-interval balmer-range
        ;;
    arcturus)
        cp /reference/arcturus/*.dat /reference/atoms.dat /reference/molecules.dat .
        awk '$1 == "Halpha" { print; found++ } END { if (found != 1) exit 1 }' /reference/hmap.dat > hmap.dat
        run innewmarcs.log /reference/innewmarcs --opa T --asc F --fn_moo /input/grid.moo
        mkdir stock halpha-window
        sed 's/^6059.0 6065.0 10.0$/6550.0 6570.0 8.0/' main.dat > halpha-window/main.dat
        run hydro2.log /reference/hydro2 --fn_main halpha-window/main.dat
        test -s Halpha
        for mode in stock halpha-window; do
            main=main.dat
            no_h=T
            if [ "$mode" = halpha-window ]; then main=halpha-window/main.dat; no_h=F; fi
            set -- --opa T --abs F --sca T --absoru T --no_atoms F --no_molecules F \
                --no_h "$no_h" --fn_main "$main"
            run "$mode.log" /reference/pfant "$@"
            mv flux.spec flux.cont flux.norm "$mode/"
            run "traced-$mode.log" /reference/traced "$@"
            for output in flux.spec flux.cont flux.norm; do
                cmp "$output" "$mode/$output"
            done
            mv blocks.trace "$mode/"
            rm -f flux.spec flux.cont flux.norm continuum.trace hydrogen.trace atomic.trace molecular.trace
        done
        tar --mtime=@0 -cf - main.dat hmap.dat modeles.mod modeles.opa Halpha \
            absoru2.dat abonds.dat dissoc.dat partit.dat atoms.dat molecules.dat stock halpha-window
        ;;
    hybrid)
        cp /input/main.dat /input/hmap.dat /input/modeles.mod /input/modeles.opa /input/Halpha .
        synthesize --no_h F
        tar --mtime=@0 -cf - flux.spec flux.cont flux.norm
        ;;
    nulbad-handoff)
        for output in flux.spec flux.cont flux.norm; do
            broaden "/input/$output" "$output.cv"
        done
        tar --mtime=@0 -cf - flux.spec.cv flux.cont.cv flux.norm.cv
        ;;
    *)
        echo 'expected baseline, arcturus, hybrid, or nulbad-handoff' >&2
        exit 2
        ;;
esac
