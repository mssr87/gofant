FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl gfortran-12=12.2.0-14+deb12u1 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /reference
COPY select-atomic.awk ./
RUN set -eu; \
    base=https://raw.githubusercontent.com/trevisanj/PFANT/49f397fa38a3e2917e4167a387bb716bd089638d; \
    for name in pfantlib.f90 innewmarcs.f90 hydro2.f90 pfant.f90 nulbad.f90 _convmol.f90; do \
        curl -fsSL "$base/fortran/$name" -o "$name"; \
    done; \
    for name in absoru2.dat hmap.dat partit.dat; do \
        curl -fsSL "$base/data/common/$name" -o "$name"; \
    done; \
    for name in abonds.dat dissoc.dat; do \
        curl -fsSL "$base/data/sun-asplund-2009/$name" -o "$name"; \
    done; \
    echo 'd5fbff4d2a0bad7727e6d99a8ce46a0b134fef0d578ab55b0ef77414c3b00a5e  pfantlib.f90' | sha256sum -c -; \
    echo 'd2986e0a957723e2295bcb697c91709ba172c9e37e5e68b74e756e00ca324d1d  innewmarcs.f90' | sha256sum -c -; \
    echo 'd29291f655f0567de1754830fe88f16d4f4bc3d9ec1156baa6d2aef2d0dfa276  hydro2.f90' | sha256sum -c -; \
    echo '149e96724b0f09fc3e876d0e1614ec0d843856a3ab713ad7d71bb597424df72f  pfant.f90' | sha256sum -c -; \
    echo '5093e38e58867282e0ab94f32be6579a76a4cd6de451289fd8ae5eb39252b45f  nulbad.f90' | sha256sum -c -; \
    echo 'd5e1079cb73ae41a226cdae33e9af4537882505661081143876140e655829721  _convmol.f90' | sha256sum -c -; \
    echo 'da954caa7b7e8ab6105787f5a79f6e50208396fdb280cbf1346416307be45088  absoru2.dat' | sha256sum -c -; \
    echo 'ef8974aebc019948e9ae32399c28bba3f7709b187244633cf11f2edb4ed7ccac  hmap.dat' | sha256sum -c -; \
    echo 'af94572da4f17f0200eace56f64e09ba13fc84b0820a3bb391cbc4b88d0cf1cb  partit.dat' | sha256sum -c -; \
    echo 'd69a4b73852dd96ebcb76c881e80f1ee1e2bf959e17ecc6de0377a7064f6d24e  abonds.dat' | sha256sum -c -; \
    echo '25b875e7bb2b9ac31c995fdbb840291c38d94eaa072098b10642645563f61e9d  dissoc.dat' | sha256sum -c -; \
    curl -fsSL "$base/data/common/atoms.dat" -o atoms.full; \
    echo '2878659f213685153facbd51dc1d48b408a0882ea5e0362b1bdad63c1c18f719  atoms.full' | sha256sum -c -; \
    awk -f select-atomic.awk atoms.full; \
    mv atoms.full atoms.dat; \
    gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian -c pfantlib.f90; \
    for name in innewmarcs hydro2 pfant nulbad; do \
        gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian "$name.f90" pfantlib.o -o "$name"; \
    done; \
    gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian _convmol.f90 pfantlib.o -o convmol

COPY select-molecular.awk ./
RUN set -eu; \
    base=https://raw.githubusercontent.com/trevisanj/PFANT/49f397fa38a3e2917e4167a387bb716bd089638d; \
    curl -fsSL "$base/data/common/molecules.dat" -o molecules.full; \
    echo 'fde97bd4426693af6a2ff942382490e10542f201ab127fbdb5038cbe916ee74d  molecules.full' | sha256sum -c -; \
    awk -f select-molecular.awk molecules.full > MgH.dat; \
    mv molecules.full molecules.dat

RUN set -eu; \
    base=https://raw.githubusercontent.com/trevisanj/PFANT/49f397fa38a3e2917e4167a387bb716bd089638d/data/arcturus; \
    mkdir arcturus; \
    for name in main.dat abonds.dat dissoc.dat; do \
        curl -fsSL "$base/$name" -o "arcturus/$name"; \
    done; \
    echo '6ebe8f3836e818bde803e8c540d8853d12dea52f3a839f30ca4a2cfddedaf352  arcturus/main.dat' | sha256sum -c -; \
    echo '1cba00e0c3f8156b4ca85350daab9e11111cf869d21c61c64f609b960f87d5d9  arcturus/abonds.dat' | sha256sum -c -; \
    echo '592ea60b78454726e4228a13e190ab05e78ad3e55543c7fba1a0fff0469c3953  arcturus/dissoc.dat' | sha256sum -c -

COPY run.sh trace-spectrum.awk ./
RUN awk -f trace-spectrum.awk pfant.f90 > traced.f90 \
    && gfortran-12 -std=legacy -O0 -ffp-contract=off -fconvert=little-endian traced.f90 pfantlib.o -o traced
ENTRYPOINT ["sh", "/reference/run.sh"]
