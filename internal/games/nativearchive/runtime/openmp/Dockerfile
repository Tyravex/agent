FROM tyravex-steam-game-runtime:a42d62fd3bf4-v6
# Add one reviewed 32-bit runtime library without running package-maintainer scripts.
# Its upstream package includes the original copyright notices; game data is never modified.
ADD --checksum=sha256:df6d8246323ba74e41a233533fa8e9523de79b3a8995486aebadc84e7fffdaef https://mirrors.edge.kernel.org/ubuntu/pool/main/g/gcc-14/libatomic1_14.2.0-4ubuntu2~24.04.2_i386.deb /tmp/openmp-libatomic.deb
RUN dpkg-deb --extract /tmp/openmp-libatomic.deb / && rm /tmp/openmp-libatomic.deb
LABEL dev.tyravex.runtime="native-openmp-v1"
