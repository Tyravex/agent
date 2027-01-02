"""Populate only pinned source and non-music server assets; never fetch a full client pack."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
import hashlib, io, json, stat, zipfile, zlib

SOURCE = Path('/source')
BUILD = Path('/opt/srb2-build')
HOSTS = {'github.com', 'release-assets.githubusercontent.com', 'objects.githubusercontent.com'}


def trusted(url):
    value = urlsplit(url)
    if value.scheme != 'https' or value.hostname not in HOSTS or value.port not in (None, 443) or value.username or value.password or value.fragment:
        raise ValueError('SRB2_SOURCE_HOST_INVALID')
    return url


class Redirect(HTTPRedirectHandler):
    max_redirections = 5

    def redirect_request(self, request, fp, code, message, headers, url):
        return super().redirect_request(request, fp, code, message, headers, trusted(url))


def safe_path(root, name):
    parts = name.split('/')
    if not name or len(name) > 240 or '\\' in name or ':' in name or any(part in ('', '.', '..') for part in parts) or PurePosixPath(name).is_absolute():
        raise ValueError('SRB2_SOURCE_PATH_INVALID')
    target = root.joinpath(*parts)
    target.parent.mkdir(parents=True, exist_ok=True)
    return target


def fetch_asset(row, url):
    extent = row['range']
    start, end, total = extent['start'], extent['end'], extent['archiveBytes']
    if row['name'] not in {'characters.pk3', 'srb2.pk3', 'zones.pk3', 'LICENSE.txt', 'LICENSE-3RD-PARTY.txt', 'README.txt'} or end - start + 1 != row['compressed'] or not 0 <= start <= end < total or row['bytes'] > 64 * 1024**2:
        raise ValueError('SRB2_ASSET_IDENTITY_INVALID')
    request = Request(trusted(url) + '?tyravex_entry=' + str(start) + '&pin=' + extent['sha256'][:16], headers={'User-Agent': 'Tyravex-SRB2-source-builder/1', 'Range': f'bytes={start}-{end}'})
    with build_opener(Redirect()).open(request, timeout=60) as response:
        trusted(response.url)
        if response.status != 206 or response.headers.get('Content-Range') != f'bytes {start}-{end}/{total}':
            raise ValueError('SRB2_RANGE_RESPONSE_INVALID')
        raw = response.read(row['compressed'] + 1)
    if len(raw) != row['compressed'] or hashlib.sha256(raw).hexdigest() != extent['sha256']:
        raise ValueError('SRB2_RANGE_INTEGRITY_INVALID')
    if row['method'] != 8:
        raise ValueError('SRB2_COMPRESSION_INVALID')
    decoder = zlib.decompressobj(-15)
    data = decoder.decompress(raw, row['bytes'] + 1)
    if not decoder.eof or decoder.unused_data or len(data) != row['bytes'] or zlib.crc32(data) != row['crc32'] or hashlib.sha256(data).hexdigest() != row['sha256']:
        raise ValueError('SRB2_ASSET_INTEGRITY_INVALID')
    safe_path(BUILD / 'server', row['name']).write_bytes(data)


def build():
    identity = json.loads((SOURCE / 'identity.json').read_bytes())
    raw = (SOURCE / 'source.zip').read_bytes()
    expected = identity['sourceZip']
    if len(raw) != expected['bytes'] or hashlib.sha256(raw).hexdigest() != expected['sha256']:
        raise ValueError('SRB2_SOURCE_INTEGRITY_INVALID')
    BUILD.mkdir(exist_ok=False)
    rows = {row['path']: row for row in identity['sourceFiles']}
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        entries = archive.infolist()
        if len(entries) != expected['entries'] or len(rows) != len(entries) or sum(entry.file_size for entry in entries) > expected['maxUnpackedBytes']:
            raise ValueError('SRB2_SOURCE_ARCHIVE_INVALID')
        seen = set()
        for entry in entries:
            row = rows.get(entry.filename)
            if row is None or entry.filename in seen or entry.flag_bits & 1 or not stat.S_ISREG(entry.external_attr >> 16) or entry.file_size != row['bytes']:
                raise ValueError('SRB2_SOURCE_ARCHIVE_INVALID')
            seen.add(entry.filename)
            data = archive.read(entry)
            if hashlib.sha256(data).hexdigest() != row['sha256']:
                raise ValueError('SRB2_SOURCE_INTEGRITY_INVALID')
            safe_path(BUILD / 'source', entry.filename).write_bytes(data)
    # Build metadata describes the exact reviewed source without changing engine or protocol code.
    metadata = '// Tyravex pinned source build.\nconst char* compbranch="SRB2_release_2.2.15";\nconst char* comprevision="' + identity['sourceCommit'][:8] + '";\nconst char* compnote="dedicated-source";\n'
    (BUILD / 'source/src/comptime.h').write_text(metadata)
    with ThreadPoolExecutor(max_workers=2) as executor:
        list(executor.map(lambda row: fetch_asset(row, identity['assetsUrl']), identity['assets']))
    (BUILD / 'identity.json').write_bytes((SOURCE / 'identity.json').read_bytes())


if __name__ == '__main__':
    build()
