"""Copy the compiled root-owned server to an empty volume, atomically and without links."""
import json
import os
import shutil
import stat
import sys
import tempfile
from pathlib import Path

SOURCE = Path("/opt/tyravex/openrct2")
SHA256 = "5a62a2e18f04603ced27b8f12453e7af23a190f6e4a4e715042808d2eb3eafd6"


def install(recipe, root=Path("/app"), source=SOURCE,
            seed=Path("/opt/tyravex/openrct2-source/test/tests/testdata/parks/small_park_with_ferris_wheel.sv6")):
    if recipe["id"] != "openrct2" or recipe["artifact"]["sha256"] != SHA256 or recipe["binary"] != "bin/openrct2-cli":
        raise ValueError("NATIVE_ARTIFACT_IDENTITY_INVALID")
    project = root / "project"
    def empty():
        if project.is_symlink() or (project.exists() and (not project.is_dir() or any(project.iterdir()))):
            raise ValueError("NATIVE_ARCHIVE_EXISTING_PROJECT")
    empty()
    marker = source / ".tyravex-openrct2-source.json"
    if marker.is_symlink() or marker.stat().st_size > 4096:
        raise ValueError("NATIVE_ARTIFACT_IDENTITY_INVALID")
    data = json.loads(marker.read_text(encoding="utf-8"))
    if data != {"version":"0.5.8", "sha256":SHA256, "bytes":31488389,
                "objectsSha256":"3252a55634db940ebca1df6c8e1f34eb53784d77d8ed99d668f4613196540c4f",
                "audioIncluded":False}:
        raise ValueError("NATIVE_ARTIFACT_IDENTITY_INVALID")
    entries = list(source.rglob("*"))
    if len(entries) > 6000 or seed.is_symlink() or seed.stat().st_size != 274329:
        raise ValueError("NATIVE_ARCHIVE_ENTRY_LIMIT")
    total = 0
    with tempfile.TemporaryDirectory(prefix=".openrct2-install-", dir=root) as temporary:
        target = Path(temporary) / "project"
        target.mkdir(mode=0o755)
        for path in entries:
            info = path.lstat()
            if path.is_symlink() or not (stat.S_ISDIR(info.st_mode) or stat.S_ISREG(info.st_mode)):
                raise ValueError("NATIVE_ARCHIVE_TYPE_INVALID")
            destination = target / path.relative_to(source)
            if path.is_dir():
                destination.mkdir(parents=True, exist_ok=True)
            else:
                total += info.st_size
                if total > 256*1024**2:
                    raise ValueError("NATIVE_ARCHIVE_UNPACK_LIMIT")
                destination.parent.mkdir(parents=True, exist_ok=True)
                with path.open("rb") as inp, destination.open("xb") as out:
                    shutil.copyfileobj(inp, out, 65536)
                os.chmod(destination, 0o644)
        binary = target / recipe["binary"]
        with binary.open("rb") as inp:
            header = inp.read(20)
            if header[:5] != b"\x7fELF\x02" or header[18:20] != b"\x3e\x00":
                raise ValueError("NATIVE_ARCHIVE_BINARY_MISSING")
        os.chmod(binary, 0o755)
        saves = target / "userdata/save"
        saves.mkdir(parents=True, mode=0o700)
        shutil.copyfile(seed, saves / "seed.sv6")
        os.chmod(saves / "seed.sv6", 0o600)
        empty()
        os.rename(target, project)
    print("NATIVE_ARCHIVE_INSTALL_COMPLETE", flush=True)


if __name__ == "__main__":
    try:
        install(json.loads(sys.argv[1]))
    except Exception as error:
        print(str(error) if isinstance(error, ValueError) and str(error).startswith("NATIVE_")
              else "NATIVE_ARCHIVE_INSTALL_FAILED", file=sys.stderr)
        raise SystemExit(1)
