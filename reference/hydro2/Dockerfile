FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl gfortran-12=12.2.0-14+deb12u1 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /reference
RUN set -eu; \
    base=https://raw.githubusercontent.com/trevisanj/PFANT/49f397fa38a3e2917e4167a387bb716bd089638d; \
    curl -fsSL "$base/fortran/hydro2.f90" -o hydro2.f90; \
    curl -fsSL "$base/fortran/pfantlib.f90" -o pfantlib.f90; \
    curl -fsSL "$base/data/common/grid.mod" -o grid.mod; \
    curl -fsSL "$base/data/common/absoru2.dat" -o absoru2.dat; \
    echo 'd29291f655f0567de1754830fe88f16d4f4bc3d9ec1156baa6d2aef2d0dfa276  hydro2.f90' | sha256sum -c -; \
    echo 'd5fbff4d2a0bad7727e6d99a8ce46a0b134fef0d578ab55b0ef77414c3b00a5e  pfantlib.f90' | sha256sum -c -; \
    echo 'fdf847c49171bd63b9a622b348771ca82923f271d59b2b785332d1d5816ab3fe  grid.mod' | sha256sum -c -; \
    echo 'da954caa7b7e8ab6105787f5a79f6e50208396fdb280cbf1346416307be45088  absoru2.dat' | sha256sum -c -; \
    gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian -c pfantlib.f90; \
    gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian hydro2.f90 pfantlib.o -o hydro2

COPY trace.awk run.sh ./
RUN awk -f trace.awk hydro2.f90 > traced.f90 \
    && gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian traced.f90 pfantlib.o -o traced

ENTRYPOINT ["sh", "/reference/run.sh"]
