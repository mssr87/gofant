#!/bin/sh
set -eu

work=$(mktemp -d)
trap 'rm -rf "$work"' 0
cd "$work"

# The pinned grid's solar model is record 415. Record 526 is the end marker.
dd if=/reference/grid.mod bs=1200 skip=414 count=1 status=none > modeles.mod
dd if=/reference/grid.mod bs=1200 skip=525 count=1 status=none >> modeles.mod
dd if=/reference/grid.mod bs=1200 skip=9 count=1 status=none > metal-poor.mod
dd if=/reference/grid.mod bs=1200 skip=525 count=1 status=none >> metal-poor.mod
cp /reference/absoru2.dat .

# Write the oxygen record at the widths expected by read_absoru2, so the
# abundance update sees an atomic mass of 16 in the alpha-enhanced cases.
awk 'NR == 9 { printf("%6d%16.5f%16.5f\n", 2, 8.66, 16); next } { print }' absoru2.dat > enhanced.dat

run_case() (
    case_name=$1
    model_file=$2
    model_parameters=$3
    metallicity=$4
    table=$5
    velocities=$6
    mkdir "$case_name"
    cd "$case_name"
    cp "../$model_file" modeles.mod
    shift 6
    printf '%s\n' "$@" > hmap.dat
    cat > main.dat <<MAIN
Sun
F 0.02 1 1 0.1
$velocities
$model_parameters
${disk:-T 1}
$metallicity
0
flux
3900 6600 100
MAIN
    /reference/hydro2 --kik "${quadrature:-0}" --interp "${interpolation:-1}" --zph "${abundance_divisor:-12}" --kq "${theory:-1}" --amores "${resonance:-T}" --fn_absoru2 "../$table" > original.log 2>&1 || {
        cat original.log >&2
        exit 1
    }
    for transition do
        line=${transition%% *}
        mv "$line" "$line.original"
    done
    /reference/traced --kik "${quadrature:-0}" --interp "${interpolation:-1}" --zph "${abundance_divisor:-12}" --kq "${theory:-1}" --amores "${resonance:-T}" --fn_absoru2 "../$table" > trace.log 2>&1 || {
        cat trace.log >&2
        exit 1
    }
    for transition do
        line=${transition%% *}
        cmp "$line.original" "$line"
    done
)

alpha='thalpha 2 3 6562.817 10.199 2442.326'
beta='thbeta 2 4 4861.342 10.199 249.628'
gamma='thgamma 2 5 4340.475 10.199 74.4776'
delta='thdelta 2 6 4101.742 10.199 32.8903'
epsilon='thepsilon 2 7 3970.070 10.199 17.72642'
sun='5777 4.44 0 0.08 0'
metal_poor='4000 1 -2 0.08 0'
varying='901
2
-10 5
0.5 2.375'
quadratic='901
3
-10 -3 5
0.5 2 2.375'

run_case thalpha modeles.mod "$sun" 0 absoru2.dat 1 "$alpha"
run_case thgamma modeles.mod "$sun" 0 absoru2.dat 1 "$gamma"
run_case metal-poor metal-poor.mod "$metal_poor" -2 absoru2.dat 1 "$alpha"
run_case varying modeles.mod "$sun" 0 absoru2.dat "$varying" "$alpha"
run_case enhanced-alpha metal-poor.mod "$metal_poor" -2 enhanced.dat 1 "$alpha"
run_case enhanced-gamma metal-poor.mod "$metal_poor" -2 enhanced.dat 1 "$gamma"
run_case enhanced-batch metal-poor.mod "$metal_poor" -2 enhanced.dat 1 "$alpha" "$gamma"
resonance=F run_case doppler modeles.mod "$sun" 0 absoru2.dat 1 "$alpha" "$gamma"
theory=0 run_case griem modeles.mod "$sun" 0 absoru2.dat 1 "$alpha" "$gamma"
theory=0 resonance=F run_case griem-doppler modeles.mod "$sun" 0 absoru2.dat 1 "$alpha" "$gamma"
disk='F 1' run_case flux6 modeles.mod "$sun" 0 absoru2.dat 1 "$alpha"
disk='F 1' quadrature=1 run_case flux26 modeles.mod "$sun" 0 absoru2.dat 1 "$alpha"
disk='T 0.5' interpolation=2 run_case flux-angle modeles.mod "$sun" 0 absoru2.dat "$quadratic" "$alpha"
interpolation=2 abundance_divisor=11.7 run_case quadratic-divisor modeles.mod "$sun" 0 absoru2.dat "$quadratic" "$alpha"
run_case balmer modeles.mod "$sun" 0 absoru2.dat 1 "$beta" "$delta" "$epsilon"
tar --mtime=@0 -cf - modeles.mod metal-poor.mod absoru2.dat enhanced.dat \
    */thalpha */thgamma balmer/thbeta balmer/thdelta balmer/thepsilon \
    */th*.ameru.dat */th*.stark.dat */th*.flux.dat */main.dat */hmap.dat
