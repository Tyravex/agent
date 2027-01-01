FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
# Eco's reviewed self-contained .NET 10 server still requires this native image library.
USER root
RUN apt-get update && apt-get install -y --no-install-recommends libgdiplus=6.1+dfsg-1build3 \
 && rm -rf /var/lib/apt/lists/*
USER 1000:1000
LABEL dev.tyravex.runtime="native-eco-v1"
