"""Install one reviewed Microsoft runtime; no remote script or package manager is evaluated."""
import hashlib
import os
from pathlib import Path, PurePosixPath
import tarfile
import tempfile
import urllib.request

URL = 'https://builds.dotnet.microsoft.com/dotnet/aspnetcore/Runtime/10.0.16/aspnetcore-runtime-10.0.16-linux-x64.tar.gz'
BYTES = 49497588
SHA512 = '83b3fb5c730d118e3dfc23b3ec3bc52b3340bf793a73ed16c1e4d15fc8baf85ebe4b4d52f5ca2dc542dda67a55c060bc8911204ba2f3217d4b644b966cf1aa72'


def extract_runtime(archive_path, destination):
    # Validate the complete manifest before creating a tree. The verified vendor distribution needs no links.
    with tarfile.open(archive_path, mode='r:gz') as archive:
        members = archive.getmembers()
        total = 0
        seen = set()
        if len(members) > 8000:
            raise ValueError('DOTNET_RUNTIME_ENTRY_LIMIT')
        for member in members:
            name = member.name
            while name.startswith('./'):
                name = name[2:]
            if not name or name == '.':
                continue
            path = PurePosixPath(name)
            if (path.is_absolute() or '..' in path.parts or '\\' in name or '\0' in name
                    or not (member.isdir() or member.isreg()) or member.issparse()
                    or name in seen or member.size < 0):
                raise ValueError('DOTNET_RUNTIME_PATH_INVALID')
            total += member.size
            if total > 256 * 1024 * 1024:
                raise ValueError('DOTNET_RUNTIME_UNPACK_LIMIT')
            seen.add(name)
        if 'dotnet' not in seen:
            raise ValueError('DOTNET_RUNTIME_BINARY_MISSING')
        destination.mkdir(mode=0o755)
        # Parent directories are newly created root-owned paths, never writable owner data.
        for member in members:
            name = member.name.removeprefix('./')
            if not name or name == '.':
                continue
            target = destination.joinpath(*PurePosixPath(name).parts)
            target.parent.mkdir(parents=True, exist_ok=True)
            if member.isdir():
                target.mkdir(exist_ok=True)
                continue
            source = archive.extractfile(member)
            with target.open('xb') as output:
                remaining = member.size
                while remaining:
                    chunk = source.read(min(remaining, 65536))
                    if not chunk:
                        raise ValueError('DOTNET_RUNTIME_TRUNCATED')
                    output.write(chunk)
                    remaining -= len(chunk)
            target.chmod(0o755 if name == 'dotnet' else 0o644)


def install_runtime(destination=Path('/opt/tyravex/dotnet')):
    if destination.exists():
        raise ValueError('DOTNET_RUNTIME_DESTINATION_EXISTS')
    destination.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='tyravex-dotnet-') as temporary:
        archive = Path(temporary) / 'runtime.tar.gz'
        digest = hashlib.sha512()
        received = 0
        with urllib.request.urlopen(URL, timeout=60) as response, archive.open('xb') as output:
            if response.geturl() != URL:
                raise ValueError('DOTNET_RUNTIME_REDIRECT_REJECTED')
            while True:
                chunk = response.read(min(65536, BYTES + 1 - received))
                if not chunk:
                    break
                received += len(chunk)
                if received > BYTES:
                    raise ValueError('DOTNET_RUNTIME_SIZE_INVALID')
                digest.update(chunk)
                output.write(chunk)
        if received != BYTES or digest.hexdigest() != SHA512:
            raise ValueError('DOTNET_RUNTIME_DIGEST_INVALID')
        extract_runtime(archive, destination)
        print('DOTNET_RUNTIME_DOWNLOAD_BYTES=' + str(received), flush=True)


if __name__ == '__main__':
    install_runtime()
