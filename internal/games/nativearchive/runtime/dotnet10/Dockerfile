FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
COPY install.py /tmp/tyravex-dotnet-install.py
RUN python3 -B /tmp/tyravex-dotnet-install.py && rm /tmp/tyravex-dotnet-install.py
ENV DOTNET_ROOT=/opt/tyravex/dotnet
ENV PATH=/opt/tyravex/dotnet:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ENV DOTNET_CLI_TELEMETRY_OPTOUT=1
LABEL dev.tyravex.runtime=native-dotnet10-v1
