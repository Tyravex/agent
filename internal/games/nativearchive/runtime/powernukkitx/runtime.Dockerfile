FROM tyravex-native-java21:d77e090ae1f6-v1
# Ubuntu Noble's reviewed distro package, isolated from other game runtimes.
USER root
RUN apt-get update && apt-get install -y --no-install-recommends python3-yaml=6.0.1-2build2 && rm -rf /var/lib/apt/lists/*
USER 1000:1000
LABEL dev.tyravex.runtime="native-powernukkitx-v1"
