FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl gfortran-12=12.2.0-14+deb12u1 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /reference
RUN set -eu; \
    revision=49f397fa38a3e2917e4167a387bb716bd089638d; \
    curl -fsSL "https://raw.githubusercontent.com/trevisanj/PFANT/$revision/fortran/innewmarcs.f90" -o innewmarcs.f90; \
    echo 'd2986e0a957723e2295bcb697c91709ba172c9e37e5e68b74e756e00ca324d1d  innewmarcs.f90' | sha256sum -c -; \
    printf "  character(*), parameter :: revision = '%s'\n" "$revision" > revision.inc; \
    sed -n '29p' innewmarcs.f90 > tolerance.inc; \
    sed -n '432p;436,445p' innewmarcs.f90 > weights.inc; \
    sed -n '1,14p;290,326p;334,348p;486,495p' innewmarcs.f90 > routines.inc

COPY driver.f90 .
RUN gfortran-12 -std=legacy -O0 -ffp-contract=off -fcheck=all driver.f90 -o generate-fixtures

ENTRYPOINT ["/reference/generate-fixtures"]
