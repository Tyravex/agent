"""Bounded extraction for reviewed ZIP releases; no archive modes or scripts are trusted."""
import os
import stat
import zipfile


def extract_zip_verified(archive_path, destination, artifact, binary, validate_name):
    with archive_path.open('rb') as raw:
        # A reviewed game archive is not a self-extracting executable or an embedded ZIP.
        if raw.read(4) != b'PK\x03\x04':
            raise ValueError('NATIVE_ARCHIVE_TYPE_INVALID')
    with zipfile.ZipFile(archive_path) as archive:
        entries = archive.infolist()
        if len(entries) > artifact['maxEntries']:
            raise ValueError('NATIVE_ARCHIVE_ENTRY_LIMIT')
        seen, checked, total = set(), [], 0
        for info in entries:
            is_directory = info.is_dir()
            mode = stat.S_IFMT(info.external_attr >> 16)
            allowed = (0, stat.S_IFDIR) if is_directory else (0, stat.S_IFREG)
            if (mode not in allowed or info.flag_bits & 1
                    or info.compress_type not in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED)
                    or info.file_size < 0 or (is_directory and info.file_size != 0)):
                raise ValueError('NATIVE_ARCHIVE_TYPE_INVALID')
            # ZipInfo truncates filename at NUL; validate the original central-directory name.
            if info.orig_filename != info.filename:
                raise ValueError('NATIVE_ARCHIVE_PATH_INVALID')
            name = validate_name(info.filename, is_directory)
            if name is None:
                continue
            if name in seen:
                raise ValueError('NATIVE_ARCHIVE_DUPLICATE_PATH')
            seen.add(name)
            total += info.file_size
            if total > artifact['maxUnpackedBytes']:
                raise ValueError('NATIVE_ARCHIVE_UNPACK_LIMIT')
            checked.append((info, name, is_directory))
        for info, name, is_directory in checked:
            target = destination.joinpath(*name.split('/'))
            target.parent.mkdir(parents=True, exist_ok=True)
            if is_directory:
                target.mkdir(exist_ok=True)
                continue
            # Only newly created files in the private staging tree may be written.
            with archive.open(info) as source, os.fdopen(os.open(
                    target, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o644), 'wb') as output:
                remaining = info.file_size
                while remaining:
                    chunk = source.read(min(65536, remaining))
                    if not chunk:
                        raise ValueError('NATIVE_ARCHIVE_TRUNCATED')
                    output.write(chunk)
                    remaining -= len(chunk)
                # Reading through EOF also validates the entry CRC in the standard ZIP reader.
                if source.read(1):
                    raise ValueError('NATIVE_ARCHIVE_UNPACK_LIMIT')
            os.chmod(target, 0o755 if name == binary else 0o644)
    executable = destination.joinpath(*binary.split('/'))
    if not executable.is_file() or executable.is_symlink() or executable.stat().st_size == 0:
        raise ValueError('NATIVE_ARCHIVE_BINARY_MISSING')
