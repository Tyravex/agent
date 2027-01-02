FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py identity.json core.csproj server.csproj TyravexHost.cs RageCoop.Core.packages.lock.json RageCoop.Server.packages.lock.json /source/
RUN python3 -B /source/source.py

FROM mcr.microsoft.com/dotnet/sdk@sha256:20ea3ff66cb468380b277c332b64cf816a385e44179a11f43fbd9385de4b0f60 AS build
USER root
COPY --from=source --chown=1000:1000 /opt/ragecoop-build /build
WORKDIR /build/build-source
USER 1000:1000
ENV HOME=/tmp DOTNET_CLI_HOME=/tmp/dotnet DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 DOTNET_PROCESSOR_COUNT=1 NUGET_PACKAGES=/build/.nuget
# Locked direct/transitive inputs, current NuGet audit, no downloaded build script.
RUN dotnet restore RageCoop.Server/RageCoop.Server.csproj --locked-mode --nologo && dotnet publish RageCoop.Server/RageCoop.Server.csproj -c Release --no-restore --output /build/runtime -p:SelfContained=false -p:UseSharedCompilation=false -m:1 --nologo && rm -f /build/runtime/*.pdb

RUN mkdir /build/package-notices && find /build/.nuget -type f \( -iname 'license*' -o -iname '*notice*' -o -name '*.nuspec' \) -exec cp --parents -- {} /build/package-notices \;

FROM tyravex-native-dotnet10:10.0.16-83b3fb5c-v1
USER root
COPY --from=build /build/runtime /opt/tyravex/ragecoop
COPY --from=build /build/package-notices /opt/tyravex/ragecoop-source/package-notices
COPY --from=source /opt/ragecoop-build /opt/tyravex/ragecoop-source
COPY --from=source /opt/ragecoop-build/identity.json /opt/tyravex/ragecoop/.tyravex-identity.json
COPY configuration.py launch.py bounded_file.py stdin_supervisor.py /opt/tyravex/ragecoop/control/
RUN chmod -R go-w /opt/tyravex/ragecoop /opt/tyravex/ragecoop-source
USER 1000:1000
ENV DOTNET_PROCESSOR_COUNT=1 DOTNET_CLI_TELEMETRY_OPTOUT=1
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-ragecoop-564d1467-dotnet10-v1"
