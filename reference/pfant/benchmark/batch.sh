# Sourced by compare.sh inside its pinned Linux container.
set -eu

width=10
phase=pipeline-batch
window=16-targets-250A
i=0
for group in 1 2 3 4; do
    for target in '5777 4.44 0' '5625 2.75 -0.25' '4275 1.55 -0.54' '4700 3.25 -0.35'; do
        i=$((i + 1))
        name=$(printf '%02d' "$i")
        metallicity=${target##* }
        case "$target" in
            5777*|5625*) composition=/reference ;;
            *) composition=/reference/arcturus ;;
        esac
        for engine in fortran go; do
            directory="$work/$engine/targets/$name"
            mkdir -p "$directory"
            sed -e "4c $target 0.0784 0" -e "6c $metallicity" -e '$c 6400.0 6650.0 10.0' \
                /reference/arcturus/main.dat > "$directory/main.dat"
            for file in grid.moo absoru2.dat partit.dat atoms.dat molecules.dat hmap.dat; do
                ln -s "../../$file" "$directory/$file"
            done
            for file in abonds.dat dissoc.dat; do
                ln -s "$composition/$file" "$directory/$file"
            done
        done
    done
done

check_batch() {
    for target in "$work"/fortran/targets/*; do
        name=${target##*/}
        for file in modeles.mod modeles.opa Halpha flux.spec flux.cont flux.norm; do
            compare_files "targets/$name/$file"
        done
    done
}

printf 'workload,phase,engine,workers,seconds,peak_rss_kib\n'
for trial in 1 2 3; do
    run_pfant
    for workers in $(if [ "$trial" = 2 ]; then echo '8 4 1'; else echo '1 4 8'; fi); do
        run_gofant "$workers"
        check_batch
    done
done
