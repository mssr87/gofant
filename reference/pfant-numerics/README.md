# PFANT numerical reference fixtures

From the GoFANT repository root, regenerate the fixture or check that a fresh run matches it byte for byte.

```sh
sh reference/pfant-numerics/generate.sh
sh reference/pfant-numerics/generate.sh --check
go test ./...
```

Docker and network access are needed to build the reference image. Fixture generation runs in the container with networking disabled. The ordinary Go test suite reads the checked-in JSON and only needs Go.

## What runs in Fortran

The [Dockerfile](Dockerfile) fetches `innewmarcs.f90` at PFANT commit `49f397fa38a3e2917e4167a387bb716bd089638d`, checks its SHA-256, and copies line ranges verbatim into Fortran include files. It pins the Debian base image and GNU Fortran 12 package. The extracted PFANT code retains its GPLv3-or-later terms. [Pinned source](https://github.com/trevisanj/PFANT/blob/49f397fa38a3e2917e4167a387bb716bd089638d/fortran/innewmarcs.f90)

- Line 29 defines `K_EQ`. The unsuffixed `1e-5` is rounded to default binary32 before assignment to `real*8`. The driver emits the compiled value and constructs adjacent binary64 values with `nearest` to exercise both sides of the strict comparison.
- Lines 432 and 436–445 are the local divisor declaration and weight calculation from `interpol_two_models`. A small wrapper exposes the two calculated weights as outputs and omits the atmospheric records.
- Lines 486–495 are `interpol`, including its direct copy when the first weight equals one. The driver passes the Fortran weights directly to it. Compilation disables contraction so both products round before addition.
- Lines 290–326 and 334–348 are `search` and `check_interval`. The driver supplies the logging buffer, a formatting stub, and `config_allow`. Logging calls record the warning or rejection branch. The fatal stub returns so the driver can emit the already-selected indices and run subsequent cases.

## How Go compares the results

The [fixture](../../internal/numerics/testdata/pfant-numerics.json) stores each floating-point value as a 16-digit hexadecimal encoding of its IEEE 754 binary64 bits. The tests compare float results bit for bit, including signed zero. One copy case passes a NaN in the second vector so multiplying it by zero would produce a different result.

The [Go tests](../../internal/numerics/pfant_reference_test.go) convert Fortran’s one-based indices to zero-based indices at comparison time. PFANT warns or rejects according to `config_allow` when the target is beyond an endpoint by **more than** `K_EQ`. Go reports either condition as `outside == true` and leaves that decision to its caller. Matching a grid point requires a distance **less than** `K_EQ`. Go’s invalid-input errors are covered by its regular unit tests.
