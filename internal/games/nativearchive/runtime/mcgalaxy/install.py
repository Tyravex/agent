"""Install only the root-owned, reviewed .NET 10 SQLite build into an empty service volume."""
import json
import os
import shutil
import stat
import sys
import tempfile
from pathlib import Path

SOURCE = Path("/opt/tyravex/mcgalaxy")
SHA256 = "f5e62a8c0d826babd8aae960e32592f16428eeb6ed20d2ed5f148cf91463a78d"
FILES = {"MCGalaxyCLI_standalone6", "MCGalaxyCLI_standalone6.dll", "MCGalaxyCLI_standalone6.deps.json",
         "MCGalaxyCLI_standalone6.runtimeconfig.json", "MCGalaxy_standalone.dll", ".tyravex-mcgalaxy-source.json"}


def install(recipe, root=Path("/app"), source=SOURCE):
    if (recipe["id"] != "mcgalaxy" or recipe["artifact"]["sha256"] != SHA256
            or recipe["binary"] != "MCGalaxyCLI_standalone6"):
        raise ValueError("NATIVE_ARTIFACT_IDENTITY_INVALID")
    project = root / "project"

    def empty():
        if project.is_symlink() or (project.exists() and (not project.is_dir() or any(project.iterdir()))):
            raise ValueError("NATIVE_ARCHIVE_EXISTING_PROJECT")

    empty()
    entries = list(source.iterdir())
    if {p.name for p in entries} != FILES:
        raise ValueError("NATIVE_ARCHIVE_ENTRY_LIMIT")
    for p in entries:
        info = p.lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_size > 4 * 1024**2:
            raise ValueError("NATIVE_ARCHIVE_TYPE_INVALID")
    data = json.loads((source / ".tyravex-mcgalaxy-source.json").read_text(encoding="utf-8"))
    if data != {"version": "1.9.5.5", "sha256": SHA256, "bytes": 4229672,
                "targetFramework": "net10.0", "sqliteOnly": True}:
        raise ValueError("NATIVE_ARTIFACT_IDENTITY_INVALID")
    runtime = json.loads((source / "MCGalaxyCLI_standalone6.runtimeconfig.json").read_text(encoding="utf-8"))
    if runtime["runtimeOptions"]["tfm"] != "net10.0":
        raise ValueError("NATIVE_ARTIFACT_IDENTITY_INVALID")
    with tempfile.TemporaryDirectory(prefix=".mcgalaxy-install-", dir=root) as temporary:
        target = Path(temporary) / "project"
        target.mkdir(mode=0o755)
        for p in entries:
            with p.open("rb") as inp, (target / p.name).open("xb") as out:
                shutil.copyfileobj(inp, out, 65536)
            os.chmod(target / p.name, 0o644)
        binary = target / recipe["binary"]
        with binary.open("rb") as inp:
            header = inp.read(20)
        if header[:5] != b"\x7fELF\x02" or header[18:20] != b"\x3e\x00":
            raise ValueError("NATIVE_ARCHIVE_BINARY_MISSING")
        os.chmod(binary, 0o755)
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
