FROM docker.io/library/eclipse-temurin@sha256:d77e090ae1f6970c047b443c6f0a6c1358b0426d44432bb5a7753408cd43de0d AS java
FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
# Add only the reviewed JRE; the native base owns Python and descriptor-safe file primitives.
COPY --from=java /opt/java/openjdk /opt/java/openjdk
ENV JAVA_HOME=/opt/java/openjdk
ENV PATH="/opt/java/openjdk/bin:${PATH}"
LABEL dev.tyravex.runtime="native-java21-v1"
