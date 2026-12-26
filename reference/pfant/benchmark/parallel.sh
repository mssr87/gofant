# Sourced by compare.sh inside its pinned Linux container.
set -eu

check_outputs() {
    case "$phase" in
        atmosphere-batch)
            for target in "$work"/fortran/targets/*; do
                name=${target##*/}
                compare_files "targets/$name/modeles.mod" "targets/$name/modeles.opa"
            done
            ;;
        hydro2) compare_files Hepsilon Hdelta Hgamma Hbeta Halpha ;;
        pfant) compare_files flux.spec flux.cont flux.norm ;;
    esac
}

# Keep the Go scheduler at eight logical CPUs even in the one-worker baseline.
run_gofant_parallel() (
    cd "$work/go"
    GOMAXPROCS=8 /input/driver measure "$window,$phase,gofant,$1" /input/driver "$phase" "$1" "$width"
)

benchmark() {
    run_pfant > /dev/null
    for workers in "$@"; do
        run_gofant_parallel "$workers" > /dev/null
        check_outputs
    done
    for repetition in 1 2 3 4 5; do
        run_pfant
        if [ "$((repetition % 2))" = 0 ]; then
            for workers in $(printf '%s\n' "$@" | sort -rn); do
                run_gofant_parallel "$workers"
            done
        else
            for workers do
                run_gofant_parallel "$workers"
            done
        fi
    done
}

printf 'workload,phase,engine,workers,seconds,peak_rss_kib\n'
width=10
i=0
for group in 1 2 3 4; do
    for target in '5777 4.44 0' '5625 2.75 -0.25' '4275 1.55 -0.54' '4700 3.25 -0.35'; do
        i=$((i + 1))
        name=$(printf '%02d' "$i")
        mkdir -p "$work/fortran/targets/$name" "$work/go/targets/$name"
        sed "4c $target 0.0784 0" /reference/arcturus/main.dat > "$work/fortran/targets/$name/main.dat"
        cp "$work/fortran/targets/$name/main.dat" "$work/go/targets/$name/main.dat"
    done
done
window=16-targets
phase=atmosphere-batch
benchmark 1 2 4 8

cat > "$work/fortran/main.dat" <<'MAIN'
Sun
F 0.02 1 1 0.1
1
5777 4.44 0 0.08 0
T 1
0
0
flux
3900 6600 10
MAIN
cp "$work/fortran/main.dat" "$work/go/main.dat"
for directory in fortran go; do
    awk '$1 ~ /^(Hepsilon|Hdelta|Hgamma|Hbeta|Halpha)$/ { print; found++ } END { if (found != 5) exit 1 }' \
        /reference/hmap.dat > "$work/$directory/hmap.dat"
done
phase=innewmarcs
run_pfant >/dev/null
cp "$work/fortran/modeles.mod" "$work/go/modeles.mod"
window=5-balmer
phase=hydro2
benchmark 1 2 4 8

# Restore the Arcturus atmosphere and H-alpha setup used for synthesis.
sed '$c 6550.0 6570.0 8.0' /reference/arcturus/main.dat > "$work/fortran/main.dat"
cp "$work/fortran/main.dat" "$work/go/main.dat"
for directory in fortran go; do
    awk '$1 == "Halpha" { print }' /reference/hmap.dat > "$work/$directory/hmap.dat"
done
phase=innewmarcs
run_pfant >/dev/null
phase=hydro2
run_pfant >/dev/null
for file in modeles.mod modeles.opa Halpha; do
    cp "$work/fortran/$file" "$work/go/$file"
done

phase=pfant
for window in 6550-6570 6500-6600 6400-6650; do
    case "$window" in
        6550-6570) width=8 ;;
        *) width=10 ;;
    esac
    sed "\$c ${window%-*}.0 ${window#*-}.0 $width.0" /reference/arcturus/main.dat > "$work/fortran/main.dat"
    cp "$work/fortran/main.dat" "$work/go/main.dat"
    benchmark 1 2 4 8
done
