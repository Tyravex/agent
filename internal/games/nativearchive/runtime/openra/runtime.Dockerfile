FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py /tmp/tyravex-openra-source.py
RUN python3 -B /tmp/tyravex-openra-source.py

FROM mcr.microsoft.com/dotnet/sdk@sha256:20ea3ff66cb468380b277c332b64cf816a385e44179a11f43fbd9385de4b0f60 AS build
COPY --from=source --chown=1000:1000 /opt/openra /build
WORKDIR /build
USER 1000:1000
ENV DOTNET_CLI_HOME=/tmp/dotnet DOTNET_CLI_TELEMETRY_OPTOUT=1 NUGET_PACKAGES=/build/.nuget DOTNET_NOLOGO=1 DOTNET_PROCESSOR_COUNT=1
# Only these three reviewed projects are built, serially, with exact dependency content hashes.
RUN set -eu; for p in OpenRA.Server OpenRA.Mods.Cnc OpenRA.Mods.D2k; do dotnet restore "$p/$p.csproj" --locked-mode --configfile NuGet.Tyravex.Config -p:TargetPlatform=linux-x64; dotnet build "$p/$p.csproj" --no-restore -c Release -nologo -m:1 -p:TargetPlatform=linux-x64; done; rm -rf /build/.nuget /build/*/obj

FROM tyravex-native-dotnet10:10.0.16-83b3fb5c-v1
# Keep corresponding source, dependency locks and upstream notices with the built engine.
COPY --from=build /build /opt/tyravex/openra
LABEL dev.tyravex.runtime="native-openra-playtest20261026-v1"
