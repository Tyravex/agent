"""Validate a pinned executable JAR as data and copy it without extracting bundled scripts."""
import os
import shutil
import stat
import zipfile


def extract_jar_verified(archive_path, destination, artifact, binary, validate_name):
    with zipfile.ZipFile(archive_path) as archive:
        entries = archive.infolist()
        if len(entries) > artifact['maxEntries']:
            raise ValueError('NATIVE_ARCHIVE_ENTRY_LIMIT')
        total, seen = 0, set()
        for info in entries:
            mode = stat.S_IFMT(info.external_attr >> 16)
            if mode not in (0, stat.S_IFREG, stat.S_IFDIR) or info.flag_bits & 1 or info.compress_type not in (0,8):
                raise ValueError('NATIVE_ARCHIVE_TYPE_INVALID')
            if info.orig_filename != info.filename:
                raise ValueError('NATIVE_ARCHIVE_PATH_INVALID')
            name = validate_name(info.filename, info.is_dir())
            if name in seen:
                raise ValueError('NATIVE_ARCHIVE_DUPLICATE_PATH')
            seen.add(name)
            total += info.file_size
            if total > artifact['maxUnpackedBytes']:
                raise ValueError('NATIVE_ARCHIVE_UNPACK_LIMIT')
        manifest = archive.getinfo('META-INF/MANIFEST.MF')
        if manifest.file_size > 8192:
            raise ValueError('NATIVE_ARCHIVE_MANIFEST_INVALID')
        data = archive.read(manifest).replace(b'\r\n', b'\n').replace(b'\r', b'\n')
        main = artifact.get('mainClass', 'mindustry.server.ServerLauncher')
        if main not in ('mindustry.server.ServerLauncher', 'com.loohp.limbo.Limbo', 'ua.nanit.limbo.NanoLimbo', 'org.powernukkitx.JarStart') or sum(line == ('Main-Class: '+main).encode() for line in data.splitlines()) != 1:
            raise ValueError('NATIVE_ARCHIVE_MANIFEST_INVALID')
    if validate_name(binary, False) != 'server.jar':
        raise ValueError('NATIVE_ARCHIVE_BINARY_MISSING')
    with archive_path.open('rb') as source, os.fdopen(os.open(destination/binary,
            os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o644), 'wb') as output:
        shutil.copyfileobj(source, output, 65536)
