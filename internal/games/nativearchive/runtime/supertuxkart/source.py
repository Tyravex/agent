"""Fetch pinned original code and positive-listed headless assets; never fetch music."""
from pathlib import Path, PurePosixPath
from urllib.parse import quote, unquote, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
import hashlib
import io
import json
import re
import stat
import tarfile
import zipfile

SOURCE_COMMIT = '1fb491f507216c5d181ccd85f29ff08eca003827'
SOURCE_SHA = '370270c7dcbecbc46b0e8fe8796ba5a64f63e4a54f1a20bca4bffd640293a596'
SOURCE_BYTES = 36166774
SOURCE_URL = 'https://codeload.github.com/supertuxkart/stk-code/tar.gz/' + SOURCE_COMMIT
ASSET_BASE = 'https://svn.code.sf.net/p/supertuxkart/code/!svn/rvr/18614/stk-assets/'
ASSET_PACKAGE_URL = 'https://github.com/Tyravex/tyravex-eggs/releases/download/tyravex.supertuxkart.server-v1.0.0/supertuxkart-1.5-server-assets.zip'
EXTENSIONS = {'.xml', '.spm', '.b3d', '.as', '.txt', '.png', '.jpg'}
AUDIO = {'.ogg', '.wav', '.mp3', '.flac', '.m4a', '.opus', '.aif', '.aiff', '.mod', '.xm', '.it', '.s3m', '.music', '.mid', '.midi'}


def canonical(name):
    parts = name.split('/')
    if (not name or len(name.encode()) > 240 or '\\' in name or ':' in name
            or any(part in ('', '.', '..') for part in parts)
            or any(ord(char) < 32 for char in name)):
        raise ValueError('SUPERTUXKART_SOURCE_PATH_INVALID')
    return parts


def safe_path(root, name):
    target = root.joinpath(*canonical(name))
    target.parent.mkdir(parents=True, exist_ok=True)
    return target


def trusted(url):
    value = urlsplit(url)
    decoded_path = unquote(value.path)
    if (value.scheme != 'https' or value.hostname not in {'svn.code.sf.net', 'codeload.github.com'}
            or value.port not in (None, 443) or value.username or value.password
            or value.fragment or value.query or '\\' in decoded_path or '..' in decoded_path.split('/')
            or not (url == SOURCE_URL or url.startswith(ASSET_BASE))):
        raise ValueError('SUPERTUXKART_SOURCE_HOST_INVALID')
    return url


def trusted_package(url):
    value = urlsplit(url)
    # GitHub's signed asset redirect is still authenticated by the compiled digest.
    if (value.scheme != 'https' or value.hostname not in {'github.com', 'release-assets.githubusercontent.com'}
            or value.port not in (None, 443) or value.username or value.password or value.fragment
            or (value.hostname == 'github.com' and url != ASSET_PACKAGE_URL)):
        raise ValueError('SUPERTUXKART_PACKAGE_HOST_INVALID')
    return url


class Redirect(HTTPRedirectHandler):
    max_redirections = 3

    def redirect_request(self, request, fp, code, message, headers, url):
        return super().redirect_request(request, fp, code, message, headers, trusted(url))


class PackageRedirect(HTTPRedirectHandler):
    max_redirections = 3

    def redirect_request(self, request, fp, code, message, headers, url):
        return super().redirect_request(request, fp, code, message, headers, trusted_package(url))


def fetch(url, size, digest):
    request = Request(trusted(url), headers={'User-Agent': 'Tyravex-SuperTuxKart-source-builder/1', 'Accept-Encoding': 'identity'})
    with build_opener(Redirect()).open(request, timeout=60) as response:
        trusted(response.url)
        if response.status != 200 or response.headers.get('Content-Encoding', 'identity') != 'identity':
            raise ValueError('SUPERTUXKART_SOURCE_RESPONSE_INVALID')
        data = response.read(size + 1)
    if len(data) != size or hashlib.sha256(data).hexdigest() != digest:
        raise ValueError('SUPERTUXKART_SOURCE_INTEGRITY_INVALID')
    return data


def validate_asset(row):
    name = row['path']
    parts = canonical(name)
    if (PurePosixPath(name).suffix.lower() not in EXTENSIONS
            or (parts[0] not in {'tracks', 'karts', 'models', 'library', 'textures'} and name not in {'licenses.txt', 'sfx/sfx.xml'})
            or (name != 'sfx/sfx.xml' and any(part.lower() in {'music', 'sfx', 'sound', 'sounds'} for part in parts))
            or type(row['bytes']) is not int or not 0 <= row['bytes'] <= 20 * 1024**2
            or re.fullmatch(r'[a-f0-9]{64}', row['sha256']) is None):
        raise ValueError('SUPERTUXKART_ASSET_IDENTITY_INVALID')


def fetch_asset(row, destination):
    validate_asset(row)
    data = fetch(ASSET_BASE + quote(row['path'], safe='/'), row['bytes'], row['sha256'])
    safe_path(destination, row['path']).write_bytes(data)


def extract_source(identity, data, destination):
    expected = identity['sourceArchive']
    if (identity['sourceCommit'] != SOURCE_COMMIT or expected['sha256'] != SOURCE_SHA
            or expected['url'] != SOURCE_URL or expected['bytes'] != SOURCE_BYTES
            or len(data) != SOURCE_BYTES or hashlib.sha256(data).hexdigest() != SOURCE_SHA
            or expected['entries'] != 4486 or expected['maxUnpackedBytes'] != 97841311):
        raise ValueError('SUPERTUXKART_SOURCE_INTEGRITY_INVALID')
    with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as archive:
        entries = archive.getmembers()
        if len(entries) != 4486 or sum(row.size for row in entries) != 97841311:
            raise ValueError('SUPERTUXKART_SOURCE_ARCHIVE_INVALID')
        seen = set()
        # Inspect the complete immutable archive before creating any files.
        for entry in entries:
            parts = canonical(entry.name)
            if (entry.name in seen or parts[0] != 'stk-code-' + SOURCE_COMMIT
                    or entry.issparse() or not (entry.isdir() or entry.isreg())
                    or PurePosixPath(entry.name).suffix.lower() in AUDIO):
                raise ValueError('SUPERTUXKART_SOURCE_ARCHIVE_INVALID')
            seen.add(entry.name)
        for entry in entries:
            parts = entry.name.split('/')[1:]
            if not parts:
                continue
            target = destination.joinpath(*parts)
            if entry.isdir():
                target.mkdir(parents=True, exist_ok=True)
            else:
                target.parent.mkdir(parents=True, exist_ok=True)
                with archive.extractfile(entry) as source, target.open('xb') as output:
                    output.write(source.read(entry.size + 1))
                target.chmod(0o644)


def extract_assets(identity, package, destination):
    expected = identity['assetPackage']
    rows = {row['path']: row for row in identity['assets']}
    if (len(rows) != 4101 or expected['url'] != ASSET_PACKAGE_URL
            or expected['format'] != 'zip' or expected['maxEntries'] != len(rows)
            or not 1 <= expected['bytes'] <= 1024**3
            or not 1 <= expected['maxUnpackedBytes'] <= 1024**3
            or package.stat().st_size != expected['bytes']):
        raise ValueError('SUPERTUXKART_PACKAGE_IDENTITY_INVALID')
    checksum = hashlib.sha256()
    with package.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b''):
            checksum.update(chunk)
    if checksum.hexdigest() != expected['sha256']:
        raise ValueError('SUPERTUXKART_PACKAGE_INTEGRITY_INVALID')
    for row in rows.values():
        validate_asset(row)
    with zipfile.ZipFile(package) as archive:
        entries = archive.infolist()
        if len(entries) != len(rows) or sum(row.file_size for row in entries) != expected['maxUnpackedBytes']:
            raise ValueError('SUPERTUXKART_PACKAGE_ARCHIVE_INVALID')
        seen = set()
        for entry in entries:
            row = rows.get(entry.filename)
            if (row is None or entry.filename in seen or entry.flag_bits & 1
                    or not stat.S_ISREG(entry.external_attr >> 16) or entry.file_size != row['bytes']):
                raise ValueError('SUPERTUXKART_PACKAGE_ARCHIVE_INVALID')
            seen.add(entry.filename)
        for entry in entries:
            row = rows[entry.filename]
            data = archive.read(entry)
            if hashlib.sha256(data).hexdigest() != row['sha256']:
                raise ValueError('SUPERTUXKART_ASSET_INTEGRITY_INVALID')
            safe_path(destination, entry.filename).write_bytes(data)


def fetch_package(expected, target):
    if (expected['url'] != ASSET_PACKAGE_URL or not 1 <= expected['bytes'] <= 1024**3
            or re.fullmatch(r'[a-f0-9]{64}', expected['sha256']) is None):
        raise ValueError('SUPERTUXKART_PACKAGE_IDENTITY_INVALID')
    request = Request(trusted_package(expected['url']), headers={'User-Agent': 'Tyravex-SuperTuxKart-builder/1', 'Accept-Encoding': 'identity'})
    count, checksum = 0, hashlib.sha256()
    with build_opener(PackageRedirect()).open(request, timeout=60) as response, target.open('xb') as output:
        trusted_package(response.url)
        if response.status != 200 or response.headers.get('Content-Encoding', 'identity') != 'identity':
            raise ValueError('SUPERTUXKART_PACKAGE_RESPONSE_INVALID')
        for chunk in iter(lambda: response.read(65536), b''):
            count += len(chunk)
            if count > expected['bytes']:
                raise ValueError('SUPERTUXKART_PACKAGE_SIZE_INVALID')
            checksum.update(chunk)
            output.write(chunk)
    if count != expected['bytes'] or checksum.hexdigest() != expected['sha256']:
        raise ValueError('SUPERTUXKART_PACKAGE_INTEGRITY_INVALID')


def build(source=Path('/source'), output=Path('/opt/stk-build')):
    identity_raw = (source / 'identity.json').read_bytes()
    if len(identity_raw) > 1024 * 1024:
        raise ValueError('SUPERTUXKART_SOURCE_IDENTITY_INVALID')
    identity = json.loads(identity_raw)
    rows = identity['assets']
    if (identity['assetRevision'] != 18614 or identity['assetsBaseUrl'] != ASSET_BASE
            or identity['noAudioPayload'] is not True or len(rows) != 4101
            or len({row['path'] for row in rows}) != len(rows)
            or sum(row['bytes'] for row in rows) > 1024**3):
        raise ValueError('SUPERTUXKART_SOURCE_IDENTITY_INVALID')
    # Validate the entire positive allowlist before any network request is made.
    for row in rows:
        validate_asset(row)
    data = fetch(SOURCE_URL, SOURCE_BYTES, SOURCE_SHA)
    output.mkdir(exist_ok=False)
    extract_source(identity, data, output / 'source')
    package = output / 'server-assets.zip'
    fetch_package(identity['assetPackage'], package)
    extract_assets(identity, package, output / 'assets')
    package.unlink()
    (output / 'identity.json').write_bytes(identity_raw)


if __name__ == '__main__':
    build()
