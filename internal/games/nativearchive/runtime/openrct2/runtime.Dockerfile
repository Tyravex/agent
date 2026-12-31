FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends cmake pkg-config ninja-build clang nlohmann-json3-dev libcurl4-openssl-dev libcrypto++-dev libfontconfig1-dev libfreetype6-dev libpng-dev libzip-dev libssl-dev libicu-dev libzstd-dev && rm -rf /var/lib/apt/lists/*
COPY source.py /tmp/tyravex-openrct2-source.py
RUN python3 -B /tmp/tyravex-openrct2-source.py && chown -R 1000:1000 /build
USER 1000:1000
# Fixed source-only headless build: no original-game installer, audio downloads or arbitrary plugins.
RUN cmake -S /build/src -B /build/out -G Ninja -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++ -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=/build/runtime -DDISABLE_GUI=ON -DENABLE_SCRIPTING=OFF -DENABLE_HEADERS_CHECK=OFF -DDOWNLOAD_TITLE_SEQUENCES=OFF -DDOWNLOAD_OBJECTS=OFF -DDOWNLOAD_OPENSFX=OFF -DDOWNLOAD_OPENMUSIC=OFF -DDOWNLOAD_REPLAYS=OFF -DDISABLE_FLAC=ON -DDISABLE_VORBIS=ON -DDISABLE_VERSION_CHECKER=ON -DDISABLE_DISCORD_RPC=ON && cmake --build /build/out --parallel 1 && cmake --install /build/out && rm -rf /build/runtime/lib && cp -R /build/objects /build/runtime/share/openrct2/object && cp /build/.tyravex-openrct2-source.json /build/runtime/ && cp /build/objects-LICENCE /build/runtime/share/doc/openrct2/objects-LICENCE

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
RUN apt-get update && apt-get install -y --no-install-recommends libzip4t64 libicu74 libfontconfig1 libfreetype6 libpng16-16t64 && rm -rf /var/lib/apt/lists/*
COPY --from=build /build/runtime /opt/tyravex/openrct2
# Corresponding GPL source and object attribution travel with the engine; compilers remain in the build stage.
COPY --from=build /build/src /opt/tyravex/openrct2-source
LABEL dev.tyravex.runtime="native-openrct2-v058-headless-v1"
