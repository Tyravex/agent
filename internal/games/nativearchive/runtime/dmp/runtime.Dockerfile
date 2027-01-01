FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py identity.json patches.json boundary.cs boundary.csproj /source/
RUN python3 -B /source/source.py

FROM mcr.microsoft.com/dotnet/sdk@sha256:20ea3ff66cb468380b277c332b64cf816a385e44179a11f43fbd9385de4b0f60 AS build
USER root
COPY --from=source --chown=1000:1000 /opt/dmp-build /build
WORKDIR /build/src
USER 1000:1000
ENV HOME=/tmp DOTNET_CLI_HOME=/tmp/dotnet DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 DOTNET_PROCESSOR_COUNT=1 NUGET_PACKAGES=/build/.nuget
# All five projects use only framework libraries. The empty local feed forbids remote package restore.
RUN dotnet publish Server/Server.csproj -c Release --output /build/runtime --source /build/src/empty-feed -p:SelfContained=false -p:NuGetAudit=true -p:NuGetAuditMode=all -m:1 --nologo
RUN dotnet publish TyravexBoundaryProbe/TyravexBoundaryProbe.csproj -c Release --output /build/boundary --source /build/src/empty-feed -p:SelfContained=false -p:NuGetAudit=true -m:1 --nologo && dotnet /build/boundary/TyravexBoundaryProbe.dll

FROM tyravex-native-dotnet10:10.0.16-83b3fb5c-v1
USER root
COPY --from=build /build/runtime /opt/tyravex/dmp
# Retain original archives, corresponding patched sources, exact patches and upstream MIT notices.
COPY --from=source /opt/dmp-build /opt/tyravex/dmp-source
COPY --from=source /opt/dmp-build/identity.json /opt/tyravex/dmp/.tyravex-identity.json
RUN mkdir -p /opt/tyravex/dmp/Plugins && ln -s /app/project/Config /opt/tyravex/dmp/Config && ln -s /app/project/Universe /opt/tyravex/dmp/Universe && ln -s /app/project/logs /opt/tyravex/dmp/logs
USER 1000:1000
ENV DOTNET_PROCESSOR_COUNT=1 DOTNET_CLI_TELEMETRY_OPTOUT=1
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-dmp-dfb2bef-dotnet10-v2"
