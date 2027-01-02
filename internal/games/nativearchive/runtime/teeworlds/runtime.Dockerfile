FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py identity.json /source/
RUN python3 -B /source/source.py

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends build-essential cmake ninja-build pkg-config zlib1g-dev libssl-dev && rm -rf /var/lib/apt/lists/*
COPY --from=source /opt/tee-build/build-source /build/source
RUN chown -R 1000:1000 /build
USER 1000:1000
# Client, media and configure-time dependency downloads are excluded.
RUN cmake -S /build/source -B /build/out -G Ninja -DCLIENT=OFF -DDOWNLOAD_GTEST=OFF -DDOWNLOAD_DEPENDENCIES=OFF -DPREFER_BUNDLED_LIBS=OFF -DDEV=ON -DCMAKE_BUILD_TYPE=Release && cmake --build /build/out --target teeworlds_srv --parallel 2

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
RUN apt-get update && apt-get install -y --no-install-recommends libssl3t64 zlib1g && rm -rf /var/lib/apt/lists/*
COPY --from=build /build/out/teeworlds_srv /opt/tyravex/teeworlds/teeworlds_srv
COPY --from=source /opt/tee-build/source /opt/tyravex/teeworlds/source
COPY --from=source /opt/tee-build/data /opt/tyravex/teeworlds/data
COPY --from=source /opt/tee-build/identity.json /opt/tyravex/teeworlds/.tyravex-identity.json
COPY --from=source /opt/tee-build/TYRAVEX-SERVER-ONLY-NOTICE.txt /opt/tyravex/teeworlds/
COPY configuration.py launch.py supervisor.py econ.py bounded_file.py stdin_supervisor.py /opt/tyravex/teeworlds/control/
RUN mkdir -p /opt/tyravex/teeworlds/data/mapres && chmod 0555 /opt/tyravex/teeworlds/teeworlds_srv && chmod -R go-w /opt/tyravex/teeworlds
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-teeworlds-4fc25a17-v1"
