FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py /tmp/tyravex-mcgalaxy-source.py
RUN python3 -B /tmp/tyravex-mcgalaxy-source.py

FROM mcr.microsoft.com/dotnet/sdk@sha256:20ea3ff66cb468380b277c332b64cf816a385e44179a11f43fbd9385de4b0f60 AS build
COPY --from=source --chown=1000:1000 /opt/mcgalaxy /build
WORKDIR /build/src
USER 1000:1000
ENV HOME=/tmp DOTNET_CLI_HOME=/tmp/dotnet DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 DOTNET_PROCESSOR_COUNT=1 NUGET_PACKAGES=/build/.nuget
# Only the standalone SQLite projects are built. No remote NuGet feed, vendor DLL or catalog command.
RUN dotnet publish CLI/MCGalaxyCLI_standalone6.csproj -c Release --output /build/runtime --source /build/src/.offline-feed -p:PublishTrimmed=false -p:PublishSingleFile=false -p:SelfContained=false -p:NuGetAudit=true -p:NuGetAuditMode=all -m:1 --nologo && rm -f /build/runtime/*.pdb

FROM tyravex-native-dotnet10:10.0.16-83b3fb5c-v1
USER root
COPY --from=build /build/runtime /opt/tyravex/mcgalaxy
COPY --from=source /opt/mcgalaxy/.tyravex-mcgalaxy-source.json /opt/tyravex/mcgalaxy/
# Retain original archive, patched corresponding sources and upstream dual-license notices.
COPY --from=source /opt/mcgalaxy /opt/tyravex/mcgalaxy-source
RUN python3 -c "import ctypes; ctypes.CDLL('libsqlite3.so.0')"
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-mcgalaxy-v1955-dotnet10-sqlite-v1"
