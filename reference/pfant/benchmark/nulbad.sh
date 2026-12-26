# Sourced by compare.sh inside its pinned Linux container.
set -eu

width=10
sed '$c 6400.0 6650.0 10.0' /reference/arcturus/main.dat > "$work/fortran/main.dat"
cp "$work/fortran/main.dat" "$work/go/main.dat"
cat > "$work/postprocess.sh" <<'POSTPROCESS'
set -eu
if [ "$2" = pipeline-nulbad ]; then
    sh "$1/pipeline.sh" "$1"
fi
for file in flux.spec flux.cont flux.norm; do
    "$1/nulbad" --fn_flux "$file" --fn_cv "$file.cv" --pat "$3" --fwhm "$4"
done
POSTPROCESS

run_pfant_nulbad() (
    cd "$work/fortran"
    /input/driver measure "$window,$phase,pfant,1" sh "$work/postprocess.sh" "$work" "$phase" "$step" "$fwhm"
)

run_gofant_nulbad() (
    cd "$work/go"
    GOMAXPROCS=4 /input/driver measure "$window,$phase,gofant,$1" /input/driver "$phase" "$1" "$width" "$step" "$fwhm"
)

check_broadened() {
    for file in flux.spec.cv flux.cont.cv flux.norm.cv; do
        awk '
            FNR == NR { original[FNR] = $0; count++; next }
            FNR <= 2 { if ($0 != original[FNR]) exit 1; next }
            {
                split(original[FNR], sample)
                diff = $2 - sample[2]
                if (diff < 0) diff = -diff
                scale = sample[2] < 0 ? -sample[2] : sample[2]
                if (NF != 2 || $1+0 != sample[1]+0 || diff > 3e-15 * scale) exit 1
            }
            END { if (FNR != count) exit 1 }
        ' "$work/fortran/$file" "$work/go/$file"
    done
}

printf 'workload,phase,engine,workers,seconds,peak_rss_kib\n'
window=250A-resampled
phase=pipeline-nulbad
step=.04
fwhm=.3
run_pfant_nulbad > /dev/null
run_gofant_nulbad 1 > /dev/null
compare_files modeles.mod modeles.opa Halpha flux.spec flux.cont flux.norm
check_broadened
for trial in 1 2 3; do
    run_pfant_nulbad
    run_gofant_nulbad 1
    run_gofant_nulbad 4
    check_broadened
done

phase=nulbad
for window in 250A-resampled 250A-wide-kernel; do
    case "$window" in
        250A-resampled) step=.04; fwhm=.3 ;;
        250A-wide-kernel) step=.02; fwhm=2 ;;
    esac
    for trial in 1 2 3 4 5; do
        run_pfant_nulbad
        run_gofant_nulbad 1
        run_gofant_nulbad 4
        check_broadened
    done
done
