FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
USER root
COPY source.py factorio_wrapper.py package.json package-lock.json identity.json /source/
RUN python3 -B /source/source.py && rm -rf /source /tmp/npm-cache
USER 1000:1000
LABEL dev.tyravex.runtime="native-clusterio-212-v2"
