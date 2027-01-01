FROM mcr.microsoft.com/dotnet/runtime@sha256:30c4b55c34a648083774dd3bd81459eebbf55e667e60b7e690035d5369f2f559 AS dotnet
FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
COPY --from=dotnet /usr/share/dotnet /opt/dotnet
COPY source.py identity.json depots.json /source/
ENV DOTNET_PROCESSOR_COUNT=2 DOTNET_CLI_TELEMETRY_OPTOUT=1
# Only compiled, hash-checked server files are requested; no music or client libraries are downloaded.
RUN python3 -B /source/source.py
FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
COPY --from=build /opt/tyravex/rehlds /opt/tyravex/rehlds
# The download tool's .NET runtime is build-only; preserve corresponding source and original notices.
RUN chmod -R go-w /opt/tyravex/rehlds
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="rehlds-315896-rgd530814-v1"
