FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl gfortran-12=12.2.0-14+deb12u1 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /reference
RUN set -eu; \
    base=https://raw.githubusercontent.com/trevisanj/PFANT/49f397fa38a3e2917e4167a387bb716bd089638d/fortran; \
    curl -fsSL "$base/innewmarcs.f90" -o innewmarcs.f90; \
    curl -fsSL "$base/pfantlib.f90" -o pfantlib.f90; \
    echo 'd2986e0a957723e2295bcb697c91709ba172c9e37e5e68b74e756e00ca324d1d  innewmarcs.f90' | sha256sum -c -; \
    echo 'd5fbff4d2a0bad7727e6d99a8ce46a0b134fef0d578ab55b0ef77414c3b00a5e  pfantlib.f90' | sha256sum -c -; \
    gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian -c pfantlib.f90; \
    gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian innewmarcs.f90 pfantlib.o -o innewmarcs

COPY make_grid.f90 run.sh ./
RUN gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian make_grid.f90 pfantlib.o -o make_grid

ENTRYPOINT ["sh", "/reference/run.sh"]
