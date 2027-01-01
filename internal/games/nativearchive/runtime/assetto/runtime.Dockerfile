FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6 AS source
USER root
COPY source.py identity.json locks.json test-locks.json /source/
RUN python3 -B /source/source.py

FROM mcr.microsoft.com/dotnet/sdk@sha256:d50f6bd1a60bcc7a16eb0ea542e5663a7ddba5308a35f106c53e5c4465873831 AS build
USER root
COPY --from=source --chown=1000:1000 /opt/assetto-build /build
WORKDIR /build/src
USER 1000:1000
ENV HOME=/tmp DOTNET_CLI_HOME=/tmp/dotnet DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 DOTNET_PROCESSOR_COUNT=2 NUGET_PACKAGES=/build/.nuget
# Locked NuGet content hashes prevent a restore from silently selecting another dependency set.
RUN dotnet publish AssettoServer/AssettoServer.csproj -c Release -r linux-x64 --self-contained true --output /build/runtime -p:MinVerVersionOverride=0.0.55-pre50-tyravex.1 -p:RuntimeFrameworkVersion=11.0.1 -p:RestoreLockedMode=true -p:RestoreDisableParallel=true -p:UseSharedCompilation=false -p:NuGetAudit=true -p:NuGetAuditMode=all -p:WarningsAsErrors=NU1901%3BNU1902%3BNU1903%3BNU1904 -m:1 --nologo
WORKDIR /build/test-src
RUN dotnet test AssettoServer.Tests/AssettoServer.Tests.csproj -c Release -r linux-x64 -p:MinVerVersionOverride=0.0.55-pre50-tyravex.1 -p:NO_SINGLE_FILE=1 -p:RestoreLockedMode=true -p:RestoreDisableParallel=true -p:UseSharedCompilation=false -p:NuGetAudit=true -p:NuGetAuditMode=all -m:1 --logger 'trx;LogFileName=assetto-source-tests.trx' --results-directory /build/test-results --nologo

FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
COPY --from=build /build/runtime /opt/tyravex/assetto
COPY --from=source /opt/assetto-build/src /opt/tyravex/assetto-source/src
COPY --from=build /build/test-results /opt/tyravex/assetto-source/test-results
# Retain the original archive, exact patch and locked corresponding source; never copy client game assets.
COPY --from=source /opt/assetto-build/identity.json /opt/tyravex/assetto/.tyravex-identity.json
COPY --from=source /opt/assetto-build /opt/tyravex/assetto-source/original
RUN mkdir -p /opt/tyravex/assetto/plugins && chmod -R go-w /opt/tyravex/assetto /opt/tyravex/assetto-source
USER 1000:1000
ENV DOTNET_PROCESSOR_COUNT=2 DOTNET_CLI_TELEMETRY_OPTOUT=1
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-assetto-28ee0bb-dotnet11-yaml1812-v1"
