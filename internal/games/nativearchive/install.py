"""Install one compiled, immutable vendor artifact into an empty service project.

No installer or post-install shell script from the archive is ever executed.
"""
import bz2
import gzip
import hashlib
import io
import json
import lzma
import os
import re
from pathlib import Path, PurePosixPath
import shutil
import stat
import sys
import tarfile
import tempfile
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener


def trusted_url(url):
    parsed = urlsplit(url)
    # Official SourceForge artifacts may redirect to one reviewed mirror label.
    # Reject lookalike domains, nested subdomains and non-HTTPS redirects.
    sourceforge = parsed.hostname == "downloads.sourceforge.net" or bool(
        re.fullmatch(r"[a-z0-9-]+\.dl\.sourceforge\.net", parsed.hostname or ""))
    if (parsed.scheme != "https" or (not sourceforge and parsed.hostname not in {
        "github.com", "codeload.github.com", "linux.multitheftauto.com", "mirror.multitheftauto.com", "mirror-cdn.multitheftauto.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "ddnet.org", "factorio.com", "dl.factorio.com", "builds.cuberite.org", "www.unrealsoftware.de", "gtaconnected.com", "cdn.modrinth.com", "lacrimesonline.com", "nwn.beamdog.net", "static.soldat.pl"
    }) or parsed.username or parsed.password or parsed.port not in (None, 443) or parsed.fragment):
        raise ValueError("NATIVE_ARTIFACT_HOST_INVALID")
    return url


class VendorRedirect(HTTPRedirectHandler):
    max_redirections = 5
    max_repeats = 2

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return super().redirect_request(req, fp, code, msg, headers, trusted_url(newurl))


def download(artifact, destination):
    if artifact.get("format") == "embedded-source":
        raise ValueError("NATIVE_SOURCE_RUNTIME_REQUIRED")
    opener = build_opener(VendorRedirect())
    resolver = globals().get("resolve_cs2d_download")
    if resolver is None:
        from cs2d_download import resolve_cs2d_download as resolver
    request = Request(trusted_url(resolver(artifact, opener)), headers={"User-Agent": "Tyravex-native-installer/1"})
    count = 0
    digest = hashlib.sha256()
    # Validate the immutable byte length and digest before any archive parsing.
    with opener.open(request, timeout=30) as response, destination.open("xb") as output:
        trusted_url(response.url)
        if response.status != 200:
            raise ValueError("NATIVE_ARTIFACT_DOWNLOAD_FAILED")
        length = response.headers.get("Content-Length")
        if length is not None and int(length) != artifact["bytes"]:
            raise ValueError("NATIVE_ARTIFACT_SIZE_INVALID")
        while chunk := response.read(65536):
            count += len(chunk)
            if count > artifact["bytes"]:
                raise ValueError("NATIVE_ARTIFACT_SIZE_INVALID")
            digest.update(chunk)
            output.write(chunk)
        output.flush()
        os.fsync(output.fileno())
    if count != artifact["bytes"] or digest.hexdigest() != artifact["sha256"]:
        raise ValueError("NATIVE_ARTIFACT_INTEGRITY_FAILED")
    print("NATIVE_ARCHIVE_DOWNLOAD_BYTES=" + str(count), flush=True)


class BoundedReader:
    """Count decompressed bytes including headers, padding and ignored metadata."""
    def __init__(self, source, maximum):
        self.source = source
        self.remaining = maximum

    def read(self, size):
        if size < 0 or size > self.remaining:
            raise ValueError("NATIVE_ARCHIVE_UNPACK_LIMIT")
        data = self.source.read(size)
        self.remaining -= len(data)
        return data


def member_name(member):
    return safe_member_name(member.name, member.isdir())


def safe_member_name(name, is_directory):
    if name.startswith("./"):
        name = name[2:]
    if name in ("", ".") and is_directory:
        return None
    name = name.rstrip("/") if is_directory else name
    parts = name.split("/")
    if (not name or len(name.encode("utf-8")) > 240 or "\\" in name or ":" in name
        or any(part in ("", ".", "..") for part in parts)
        or any(ord(char) < 32 or ord(char) == 127 for char in name)
        or PurePosixPath(name).is_absolute()):
        raise ValueError("NATIVE_ARCHIVE_PATH_INVALID")
    return name


class XzReader:
    """Stream one XZ artifact with a bounded dictionary as well as bounded output."""
    def __init__(self, source):
        self.source = source
        self.decoder = lzma.LZMADecompressor(format=lzma.FORMAT_XZ, memlimit=128 * 1024 * 1024)

    def read(self, size):
        output = bytearray()
        while len(output) < size and not self.decoder.eof:
            data = self.source.read(65536) if self.decoder.needs_input else b""
            if not data and self.decoder.needs_input:
                raise ValueError("NATIVE_ARCHIVE_TRUNCATED")
            output.extend(self.decoder.decompress(data, max_length=size-len(output)))
        if self.decoder.eof and (self.decoder.unused_data or self.source.read(1)):
            raise ValueError("NATIVE_ARCHIVE_TRAILING_DATA")
        return bytes(output)


def extract_verified(archive_path, destination, artifact, binary):
    """Reject links/special entries and write only new regular files in a private staging tree."""
    if artifact["format"] == "jar":
        extractor = globals().get("extract_jar_verified")
        if extractor is None:
            from extraction_jar import extract_jar_verified as extractor
        return extractor(archive_path, destination, artifact, binary, safe_member_name)
    if artifact["format"] == "elf":
        extractor = globals().get("extract_elf_verified")
        if extractor is None:
            from extraction_elf import extract_elf_verified as extractor
        return extractor(archive_path, destination, artifact, binary, safe_member_name)
    if artifact["format"] == "zip":
        # The embedded runner already defines this helper; local Python tests import its owning module.
        extractor = globals().get("extract_zip_verified")
        if extractor is None:
            from extraction_zip import extract_zip_verified as extractor
        return extractor(archive_path, destination, artifact, binary, safe_member_name)
    seen = set()
    count = total = 0
    with archive_path.open("rb") as compressed:
        source = (XzReader(compressed) if artifact["format"] == "tar.xz" else
                  gzip.GzipFile(fileobj=compressed) if artifact["format"] == "tar.gz" else bz2.BZ2File(compressed))
        reader = BoundedReader(source, artifact["maxUnpackedBytes"])
        with tarfile.open(fileobj=reader, mode="r|") as archive:
            for member in archive:
                count += 1
                if count > artifact["maxEntries"]:
                    raise ValueError("NATIVE_ARCHIVE_ENTRY_LIMIT")
                # This exact pinned headless build contains an unused compatibility
                # alias. Omit it; no link is ever materialized or followed.
                if (artifact['sha256'] == '4ef7232b6b20303e595820b8fa33f3e71c74e0952fc6defeb7bdd45ae449114c'
                        and binary == 'luanti/bin/luantiserver' and member.issym()
                        and member.name == 'luanti/bin/minetestserver' and member.linkname == 'luantiserver'):
                    if member.name in seen:
                        raise ValueError('NATIVE_ARCHIVE_DUPLICATE_PATH')
                    seen.add(member.name)
                    continue
                if not (member.isdir() or member.isreg()) or member.issparse():
                    raise ValueError("NATIVE_ARCHIVE_TYPE_INVALID")
                name = member_name(member)
                if name is None:
                    continue
                if name in seen:
                    raise ValueError("NATIVE_ARCHIVE_DUPLICATE_PATH")
                seen.add(name)
                target = destination.joinpath(*name.split("/"))
                # Parents exist only in this freshly created, private tree; no archive links are allowed.
                target.parent.mkdir(parents=True, exist_ok=True)
                if member.isdir():
                    target.mkdir(exist_ok=True)
                    continue
                total += member.size
                if member.size < 0 or total > artifact["maxUnpackedBytes"]:
                    raise ValueError("NATIVE_ARCHIVE_UNPACK_LIMIT")
                source_file = archive.extractfile(member)
                if source_file is None:
                    raise ValueError("NATIVE_ARCHIVE_TRUNCATED")
                flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW
                with os.fdopen(os.open(target, flags, 0o644), "wb") as output:
                    remaining = member.size
                    while remaining:
                        chunk = source_file.read(min(65536, remaining))
                        if not chunk:
                            raise ValueError("NATIVE_ARCHIVE_TRUNCATED")
                        output.write(chunk)
                        remaining -= len(chunk)
                    output.flush()
                # No setuid bits or executable archive scripts are inherited.
                os.chmod(target, 0o755 if name == binary else 0o644)
        # Consume the remaining bounded compressed stream to detect truncation/bombs after the tar terminator.
        while reader.remaining and reader.read(min(65536, reader.remaining)):
            pass
        if reader.remaining == 0 and source.read(1):
            raise ValueError("NATIVE_ARCHIVE_UNPACK_LIMIT")
    executable = destination.joinpath(*binary.split("/"))
    if not executable.is_file() or executable.is_symlink() or executable.stat().st_size == 0:
        raise ValueError("NATIVE_ARCHIVE_BINARY_MISSING")


def empty_project(project):
    try:
        metadata = project.lstat()
    except FileNotFoundError:
        return
    if not stat.S_ISDIR(metadata.st_mode) or any(project.iterdir()):
        raise ValueError("NATIVE_ARCHIVE_EXISTING_PROJECT")


def install(recipe, root=Path("/app")):
    project = root / "project"
    empty_project(project)
    # Staging on the service volume makes the final rename atomic. It never removes an existing world.
    with tempfile.TemporaryDirectory(prefix=".native-install-", dir=root) as temporary:
        temporary = Path(temporary)
        artifact = temporary / "artifact.bin"
        download(recipe["artifact"], artifact)
        staging = temporary / "project"
        staging.mkdir(mode=0o700)
        extract_verified(artifact, staging, recipe["artifact"], recipe["binary"])
        support = recipe.get("supportArtifact")
        if recipe["id"] == "multi-theft-auto":
            helper = globals().get("install_mta_packages")
            if helper is None:
                from mta_install import install_mta_packages as helper
            helper(recipe, temporary, staging, download, extract_verified)
        elif support:
            if recipe["id"] not in ("cs2d", "luanti"):
                raise ValueError("NATIVE_ARTIFACT_SUPPORT_INVALID")
            # Both independent digests must pass in the same private staging tree before the atomic rename.
            supporting = temporary / "support.zip"
            download(support, supporting)
            if recipe['id'] == 'cs2d':
                extract_verified(supporting, staging, support, "CS2D")
                os.chmod(staging / "CS2D", 0o644)
            elif recipe['id'] == 'luanti':
                # Both reviewed packages commit together. The game archive is data
                # until normal application start; no downloaded installer runs.
                prefix = 'minetest_game-2617ea9081882955f16a98bb0298fab656e351eb'
                game_staging = temporary / 'game'
                game_staging.mkdir(mode=0o700)
                extract_verified(supporting, game_staging, support, prefix + '/game.conf')
                os.chmod(game_staging / prefix / 'game.conf', 0o644)
                os.rename(game_staging / prefix, staging / 'luanti/games/minetest_game')
            else:
                raise ValueError('NATIVE_ARCHIVE_SUPPORT_UNSUPPORTED')
        empty_project(project)
        os.chmod(staging, 0o755)
        # Linux refuses to replace a non-empty directory if an owner writes after the preceding check.
        os.rename(staging, project)
    print("NATIVE_ARCHIVE_INSTALL_COMPLETE", flush=True)


if __name__ == "__main__":
    try:
        install(json.loads(sys.argv[1]))
    except Exception as error:
        # Do not expose signed redirect URLs, local paths or server credentials in task errors.
        print(str(error) if isinstance(error, ValueError) and str(error).startswith("NATIVE_") else "NATIVE_ARCHIVE_INSTALL_FAILED", file=sys.stderr)
        raise SystemExit(1)
