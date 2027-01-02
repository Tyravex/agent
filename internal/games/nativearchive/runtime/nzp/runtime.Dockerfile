FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py identity.json source-files.json server-files.json source-patch.json dedicated-posix.h dedicated-io-test.c.in build-info.h /source/
COPY vendor /source/vendor
RUN python3 -B /source/source.py

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
RUN apt-get update && apt-get install -y --no-install-recommends build-essential pkg-config libsdl2-dev libsdl2-mixer-dev libgl-dev ffmpeg xxd && rm -rf /var/lib/apt/lists/*
COPY --from=source /opt/nzp-build /build
WORKDIR /build/src
ENV CFLAGS="-O2"
# Partial lines, overflow, NUL, EOF and both stop signals are checked against the actual C adapter.
RUN cc -std=gnu99 -Wall -Wextra -Werror dedicated-io-test.c -o /tmp/dedicated-io-test && /tmp/dedicated-io-test && make -f Makefile.sdl -j2

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
RUN apt-get update && apt-get install -y --no-install-recommends libsdl2-mixer-2.0-0 && rm -rf /var/lib/apt/lists/*
COPY --from=build /build/src/build/sdl/nzportable /opt/tyravex/nzp/nzportable
COPY --from=source /opt/nzp-build/server /opt/tyravex/nzp/server
COPY --from=build /build /opt/tyravex/nzp/source
COPY --from=source /opt/nzp-build/identity.json /opt/tyravex/nzp/.tyravex-identity.json
# Keep corresponding engine/QuakeC source, the exact adapter, corrected cJSON and original licenses.
RUN chmod 755 /opt/tyravex/nzp/nzportable && chmod -R go-w /opt/tyravex/nzp
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-nzp-e983e288-cjson6d9f2443-io1-v1"
