FROM mcr.microsoft.com/dotnet/runtime@sha256:30c4b55c34a648083774dd3bd81459eebbf55e667e60b7e690035d5369f2f559 AS dotnet
FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS build
USER root
COPY --from=dotnet /usr/share/dotnet /opt/dotnet
COPY source.py identity.json depots.json /source/
ENV DOTNET_PROCESSOR_COUNT=2 DOTNET_CLI_TELEMETRY_OPTOUT=1
RUN python3 -B /source/source.py
FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
COPY --from=build /opt/tyravex/solace /opt/tyravex/solace
COPY configuration.py launch.py supervisor.py install.py bounded_file.py /opt/tyravex/solace/control/
RUN chmod -R go-w /opt/tyravex/solace && ln -s /app/.native-solace/logs "/opt/tyravex/solace/base/Solace Crafting_Data/ServerLogs"
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="solace-27525334-ubuntu24-v2"
