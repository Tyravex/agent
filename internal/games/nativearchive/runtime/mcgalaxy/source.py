"""Prepare pinned upstream sources and only the reviewed SQLite-only .NET 10 build."""
import hashlib
import json
import os
import shutil
import tarfile
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

SOURCE_URL = "https://codeload.github.com/ClassiCube/MCGalaxy/tar.gz/refs/tags/1.9.5.5"
SOURCE_SHA = "f5e62a8c0d826babd8aae960e32592f16428eeb6ed20d2ed5f148cf91463a78d"
SOURCE_BYTES = 4229672
IDENTITY = {"version": "1.9.5.5", "sha256": SOURCE_SHA, "bytes": SOURCE_BYTES,
            "targetFramework": "net10.0", "sqliteOnly": True}


def trusted(url):
    p = urlsplit(url)
    if (p.scheme != "https" or p.hostname not in {"github.com", "codeload.github.com"}
            or p.username or p.password or p.port not in (None, 443) or p.fragment):
        raise ValueError("MCGALAXY_SOURCE_HOST_INVALID")
    return url


class Redirect(HTTPRedirectHandler):
    max_redirections = 3

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return super().redirect_request(req, fp, code, msg, headers, trusted(newurl))


def prepare(root=Path("/opt/mcgalaxy")):
    root.mkdir(parents=True)
    source, archive = root / "src", root / "source.tar.gz"
    source.mkdir()
    checksum, count = hashlib.sha256(), 0
    with build_opener(Redirect()).open(Request(trusted(SOURCE_URL), headers={
            "User-Agent": "Tyravex-MCGalaxy-builder/1"}), timeout=45) as inp, archive.open("xb") as out:
        trusted(inp.url)
        if inp.status != 200:
            raise ValueError("MCGALAXY_SOURCE_DOWNLOAD_FAILED")
        while chunk := inp.read(65536):
            count += len(chunk)
            if count > SOURCE_BYTES:
                raise ValueError("MCGALAXY_SOURCE_SIZE_INVALID")
            checksum.update(chunk)
            out.write(chunk)
    if count != SOURCE_BYTES or checksum.hexdigest() != SOURCE_SHA:
        raise ValueError("MCGALAXY_SOURCE_INTEGRITY_FAILED")
    with tarfile.open(archive, "r:gz") as package:
        entries = package.getmembers()
        if len(entries) > 2000 or sum(m.size for m in entries) > 32 * 1024**2:
            raise ValueError("MCGALAXY_SOURCE_LIMIT")
        seen = set()
        for item in entries:
            p = PurePosixPath(item.name)
            if (not p.parts or p.is_absolute() or ".." in p.parts or "\\" in item.name or ":" in item.name
                    or any(ord(c) < 32 for c in item.name) or p.parts[0] != "MCGalaxy-1.9.5.5"
                    or p.suffix.lower() in {".mp3", ".ogg", ".wav", ".flac", ".mid", ".midi", ".m4a"}
                    or p in seen or item.issparse() or not (item.isdir() or item.isreg())):
                raise ValueError("MCGALAXY_SOURCE_ENTRY_INVALID")
            seen.add(p)
            if len(p.parts) == 1:
                continue
            target = source.joinpath(*p.parts[1:])
            if item.isdir():
                target.mkdir(parents=True, exist_ok=True)
            else:
                target.parent.mkdir(parents=True, exist_ok=True)
                with package.extractfile(item) as inp, target.open("xb") as out:
                    shutil.copyfileobj(inp, out, 65536)
                os.chmod(target, 0o644)
    for relative in ("CLI/MCGalaxyCLI_standalone6.csproj", "MCGalaxy/MCGalaxy_standalone.csproj"):
        project = source / relative
        text = project.read_text(encoding="utf-8")
        original = "<TargetFramework>net6.0</TargetFramework>"
        if text.count(original) != 1 or "<PackageReference" in text:
            raise ValueError("MCGALAXY_PROJECT_IDENTITY_INVALID")
        text = text.replace(original, "<TargetFramework>net10.0</TargetFramework>")
        text = text.replace("<PublishTrimmed>true</PublishTrimmed>", "<PublishTrimmed>false</PublishTrimmed>")
        text = text.replace("<PublishSingleFile>true</PublishSingleFile>", "<PublishSingleFile>false</PublishSingleFile>")
        project.write_text(text, encoding="utf-8")
    # These standalone projects use the BCL and system SQLite, never old MySQL DLLs
    # or a remote compiler. Restore has an empty local feed and cannot fetch packages.
    (source / ".offline-feed").mkdir()
    (root / ".tyravex-mcgalaxy-source.json").write_text(json.dumps(IDENTITY) + "\n", encoding="utf-8")


if __name__ == "__main__":
    prepare()
