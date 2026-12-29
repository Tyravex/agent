FROM docker.io/library/eclipse-temurin@sha256:24dd15ea22d69a0e802f9ed1dea120a2778de842c327586c9395e47d57a8f788
USER root
RUN apt-get update && apt-get install -y --no-install-recommends python3 curl unzip && rm -rf /var/lib/apt/lists/* \
 && curl --fail --show-error --silent --proto '=https' --tlsv1.2 --max-time 120 https://downloader.hytale.com/hytale-downloader.zip -o /tmp/downloader.zip \
 && echo '9f6939cce346d2ad09490728bbd4b8a5bbe5cb3fd7f3934f2b52e3f2fa0b0aaf  /tmp/downloader.zip' | sha256sum --check - \
 && unzip -p /tmp/downloader.zip hytale-downloader-linux-amd64 > /opt/hytale-downloader && chmod 755 /opt/hytale-downloader && rm /tmp/downloader.zip
COPY extract.py /opt/tyravex-hytale-extract.py
LABEL dev.tyravex.runtime="hytale-v1"
