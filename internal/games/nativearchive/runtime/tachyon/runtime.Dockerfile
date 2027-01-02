FROM tyravex-native-java21:d77e090ae1f6-v1
USER root
COPY source.py identity.json /source/
RUN python3 -B /source/source.py
COPY configuration.py launch.py supervisor.py bounded_file.py stdin_supervisor.py /opt/tyravex/tachyon/control/
RUN chmod -R go-w /opt/tyravex/tachyon
USER 1000:1000
ENTRYPOINT []
LABEL dev.tyravex.runtime="native-tachyon-7e1ecdc0-java21-v1"
