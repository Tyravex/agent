"""Build inputs are immutable official archives; never execute vendor download scripts."""
import hashlib
import io
import json
import os
import shutil
import stat
import tarfile
import zipfile
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

SOURCE_URL = "https://codeload.github.com/OpenRCT2/OpenRCT2/tar.gz/refs/tags/v0.5.8"
SOURCE_SHA = "5a62a2e18f04603ced27b8f12453e7af23a190f6e4a4e715042808d2eb3eafd6"
SOURCE_BYTES = 31488389
OBJECTS_URL = "https://github.com/OpenRCT2/objects/releases/download/v1.8.1/objects.zip"
OBJECTS_SHA = "3252a55634db940ebca1df6c8e1f34eb53784d77d8ed99d668f4613196540c4f"
AUDIO = {".mp3", ".ogg", ".flac", ".wav", ".mid", ".midi", ".m4a", ".aud", ".opus"}


def trusted(url):
    value = urlsplit(url)
    if (value.scheme != "https" or value.hostname not in {
            "github.com", "codeload.github.com", "raw.githubusercontent.com",
            "release-assets.githubusercontent.com", "objects.githubusercontent.com"}
            or value.username or value.password or value.port not in (None, 443) or value.fragment):
        raise ValueError("OPENRCT2_SOURCE_HOST_INVALID")
    return url


class Redirect(HTTPRedirectHandler):
    max_redirections = 5
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return super().redirect_request(req, fp, code, msg, headers, trusted(newurl))


def fetch(url, target, size, digest):
    count, checksum = 0, hashlib.sha256()
    with build_opener(Redirect()).open(Request(trusted(url), headers={
            "User-Agent": "Tyravex-OpenRCT2-builder/1"}), timeout=45) as inp, target.open("xb") as out:
        trusted(inp.url)
        if inp.status != 200:
            raise ValueError("OPENRCT2_SOURCE_DOWNLOAD_FAILED")
        while chunk := inp.read(65536):
            count += len(chunk)
            if count > size:
                raise ValueError("OPENRCT2_SOURCE_SIZE_INVALID")
            checksum.update(chunk)
            out.write(chunk)
    if count != size or checksum.hexdigest() != digest:
        raise ValueError("OPENRCT2_SOURCE_INTEGRITY_FAILED")


def safe_path(name):
    path = PurePosixPath(name)
    if (path.is_absolute() or ".." in path.parts or "\\" in name or ":" in name
            or any(ord(c) < 32 for c in name) or path.suffix.lower() in AUDIO):
        raise ValueError("OPENRCT2_SOURCE_PATH_INVALID")
    return path


def prepare(root=Path("/build")):
    source, objects = root / "src", root / "objects"
    source.mkdir(parents=True)
    objects.mkdir()
    archive = root / "source.tar.gz"
    fetch(SOURCE_URL, archive, SOURCE_BYTES, SOURCE_SHA)
    with tarfile.open(archive, "r:gz") as package:
        members = package.getmembers()
        if len(members) > 16000 or sum(m.size for m in members) > 128*1024**2:
            raise ValueError("OPENRCT2_SOURCE_LIMIT")
        seen = set()
        for member in members:
            path = safe_path(member.name)
            if member.name in seen or member.issparse() or not (member.isdir() or member.isreg()):
                raise ValueError("OPENRCT2_SOURCE_TYPE_INVALID")
            seen.add(member.name)
            if path.parts[0] != "OpenRCT2-0.5.8":
                raise ValueError("OPENRCT2_SOURCE_VERSION_INVALID")
            if len(path.parts) == 1:
                continue
            target = source.joinpath(*path.parts[1:])
            if member.isdir():
                target.mkdir(parents=True, exist_ok=True)
            else:
                target.parent.mkdir(parents=True, exist_ok=True)
                with package.extractfile(member) as inp, target.open("xb") as out:
                    shutil.copyfileobj(inp, out, 65536)
                os.chmod(target, 0o644)
    archive.unlink()
    archive = root / "objects.zip"
    fetch(OBJECTS_URL, archive, 11207613, OBJECTS_SHA)
    nested_size = 0
    with zipfile.ZipFile(archive) as package:
        entries = package.infolist()
        if len(entries) > 3000 or sum(m.file_size for m in entries) > 32*1024**2:
            raise ValueError("OPENRCT2_OBJECTS_LIMIT")
        seen = set()
        for member in entries:
            path = safe_path(member.filename)
            if member.filename in seen or stat.S_ISLNK(member.external_attr >> 16):
                raise ValueError("OPENRCT2_OBJECTS_PATH_INVALID")
            seen.add(member.filename)
            if member.is_dir():
                continue
            if path.suffix not in (".json", ".parkobj"):
                raise ValueError("OPENRCT2_OBJECTS_TYPE_INVALID")
            data = package.read(member)
            if path.suffix == ".parkobj":
                with zipfile.ZipFile(io.BytesIO(data)) as inner:
                    if len(inner.infolist()) > 2000:
                        raise ValueError("OPENRCT2_OBJECTS_LIMIT")
                    for child in inner.infolist():
                        sub = safe_path(child.filename)
                        nested_size += child.file_size
                        if (nested_size > 256*1024**2 or stat.S_ISLNK(child.external_attr >> 16)
                                or (sub.suffix not in (".json", ".png", "")
                                    and child.filename not in ("images.dat", "images2.dat"))):
                            raise ValueError("OPENRCT2_OBJECTS_TYPE_INVALID")
            target = objects.joinpath(*path.parts)
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
    archive.unlink()
    fetch("https://raw.githubusercontent.com/OpenRCT2/objects/v1.8.1/LICENCE",
          root / "objects-LICENCE", 18658,
          "f5b745ef98087f531e719ee8ca6a96809444573ecc7173c6fa68eaad39b3cc3f")
    (root / ".tyravex-openrct2-source.json").write_text(json.dumps({
        "version": "0.5.8", "sha256": SOURCE_SHA, "bytes": SOURCE_BYTES,
        "objectsSha256": OBJECTS_SHA, "audioIncluded": False}) + "\n", encoding="utf-8")


if __name__ == "__main__":
    prepare()
