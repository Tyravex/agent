# Pinned NZ:P server-only inputs

Upstream replaces assets under the moving `newest` and `bleeding-edge` tags.
These reviewed, audio-free inputs keep a previously tested build reproducible;
updates require explicit review and new checksums, never a weakened hash check.

- `ndu-map.zip`: only `nzp/maps/ndu.bsp`, repacked from the previously verified
  byte range of assets release file 893148798 (`pc-nzp-assets.zip`), commit
  `2a0160faa37b9e5cf538128a7dba8a81621f4ec6`. Assets use CC BY-SA 4.0;
  retain `LICENSE.assets.md` and the upstream attribution. No map content was
  modified; only the transport archive was repacked. The original source is
  https://github.com/nzp-team/assets/tree/2a0160faa37b9e5cf538128a7dba8a81621f4ec6 .
- `quakec-standard.zip`: the unmodified official `progs.dat` archive for commit
  `383b8f75993239396e90d86e400c627bbaf2b249`, release asset 934829854.
- `quakec-source.zip`: the exact corresponding GPL source archive from
  https://github.com/nzp-team/quakec/tree/383b8f75993239396e90d86e400c627bbaf2b249 .
  Original license notices remain in this source archive and the final image.

Compiled `identity.json` records exact sizes and SHA-256 for both transport
archives and extracted files. No audio, music or client pack is included.
