FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py source.zip identity.json /source/
RUN python3 -B /source/source.py

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends build-essential pkg-config zlib1g-dev libpng-dev libcurl4-openssl-dev && rm -rf /var/lib/apt/lists/*
COPY --from=source /opt/srb2-build/source /build
# Dedicated upstream code excludes SDL, graphics, music playback and UPnP. Integrity checks stay enabled.
RUN make -C /build/src -j2 -o comptime.c DEDICATED=1 LINUX64=1 NOHW=1 NOUPNP=1 NOGME=1 NOOPENMPT=1 NOMIXER=1

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
RUN apt-get update && apt-get install -y --no-install-recommends libpng16-16t64 libcurl4t64 zlib1g && rm -rf /var/lib/apt/lists/*
COPY --from=build /build/bin/lsrb2d /opt/tyravex/srb2/lsrb2d
COPY --from=build /build /opt/tyravex/srb2/source
COPY --from=source /opt/srb2-build/server /opt/tyravex/srb2/server
COPY --from=source /opt/srb2-build/identity.json /opt/tyravex/srb2/.tyravex-identity.json
RUN chmod 755 /opt/tyravex/srb2/lsrb2d && chmod -R go-w /opt/tyravex/srb2
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-srb2-8701ef41-v1"
