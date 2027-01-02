FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py identity.json /source/
RUN python3 -B /source/source.py

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends build-essential cmake ninja-build pkg-config libcurl4-openssl-dev libssl-dev libsqlite3-dev zlib1g-dev && rm -rf /var/lib/apt/lists/*
COPY --from=source /opt/stk-build/source /build/source
RUN chown -R 1000:1000 /build
USER 1000:1000
# Stock headless engine: no graphics/audio backend or arbitrary catalog installer.
RUN cmake -S /build/source -B /build/out -G Ninja -DSERVER_ONLY=ON -DCHECK_ASSETS=OFF -DUSE_SQLITE3=ON -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=/opt/tyravex/supertuxkart -DSTK_INSTALL_DATA_DIR=/opt/tyravex/supertuxkart && cmake --build /build/out --parallel 2

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
RUN apt-get update && apt-get install -y --no-install-recommends libcurl4t64 libsqlite3-0 libssl3t64 zlib1g && rm -rf /var/lib/apt/lists/*
COPY --from=build /build/out/bin/supertuxkart /opt/tyravex/supertuxkart/supertuxkart
COPY --from=source /opt/stk-build/source /opt/tyravex/supertuxkart/source
COPY --from=source /opt/stk-build/source/data /opt/tyravex/supertuxkart/data
COPY --from=source /opt/stk-build/assets /opt/tyravex/supertuxkart/data
COPY --from=source /opt/stk-build/identity.json /opt/tyravex/supertuxkart/.tyravex-identity.json
COPY configuration.py launch.py supervisor.py server_query.py bounded_file.py stdin_supervisor.py /opt/tyravex/supertuxkart/control/
# Retain original source and attribution with the immutable runtime. No music is fetched.
RUN mkdir -p /opt/tyravex/supertuxkart/data/music /opt/tyravex/supertuxkart/data/sfx && cp /etc/ssl/certs/ca-certificates.crt /opt/tyravex/supertuxkart/data/cacert.pem && chmod 0555 /opt/tyravex/supertuxkart/supertuxkart && chmod -R go-w /opt/tyravex/supertuxkart
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-supertuxkart-1fb491f5-r18614-v1"
