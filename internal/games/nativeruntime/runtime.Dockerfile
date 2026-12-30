FROM docker.io/steamcmd/steamcmd@sha256:a42d62fd3bf4f0a70d4d83c16dfd03a080a50ab02dab91cf2e32e6084e14a509
USER root
RUN apt-get update && apt-get install -y --no-install-recommends python3 libatomic1 libpulse0 libglu1-mesa libgl1 libxcursor1 libxrandr2 libxi6 libsdl2-2.0-0 \
 && rm -rf /var/lib/apt/lists/* \
 && cp -a /root/.local/share/Steam/steamcmd /opt/steamcmd && chmod -R a+rX /opt/steamcmd
# Some native games use getpwuid instead of HOME. Keep both in the persistent service volume.
RUN usermod --home /app/.steam-home "$(getent passwd 1000 | cut -d: -f1)"
# Native games require both reviewed libcurl ABIs; keep vendor libraries untouched.
RUN apt-get update && apt-get install -y --no-install-recommends libcurl4t64 libcurl3t64-gnutls xdg-user-dirs \
 && rm -rf /var/lib/apt/lists/*
# Keep each service identity outside its editable project and stable across container restarts.
RUN rm -f /etc/machine-id && ln -s /app/.machine-id /etc/machine-id
LABEL dev.tyravex.runtime="native-steam-v6"
