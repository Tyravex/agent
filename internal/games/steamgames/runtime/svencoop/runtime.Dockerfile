FROM mcr.microsoft.com/dotnet/runtime@sha256:30c4b55c34a648083774dd3bd81459eebbf55e667e60b7e690035d5369f2f559 AS dotnet
FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
COPY --from=dotnet /usr/share/dotnet /opt/dotnet
COPY source.py identity.json depots.json /source/
ENV DOTNET_PROCESSOR_COUNT=2 DOTNET_CLI_TELEMETRY_OPTOUT=1
RUN python3 -B /source/source.py
FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
# Prefer maintained Ubuntu cURL over the game's bundled 32-bit cURL; leave vendor files intact.
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends libcurl4t64:i386 ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /opt/tyravex/svencoop /opt/tyravex/svencoop
RUN chmod -R go-w /opt/tyravex/svencoop
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="svencoop-16648738-ubuntu24-v1"
