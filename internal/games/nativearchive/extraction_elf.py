"""Install exactly one reviewed ELF64 executable; never interpret vendor scripts."""
import os


def extract_elf_verified(source, destination, artifact, binary, safe_name):
    name = safe_name(binary, False)
    if not name or '/' in name or artifact['maxEntries'] != 1 or not 1 <= artifact['bytes'] <= artifact['maxUnpackedBytes']:
        raise ValueError('NATIVE_ARCHIVE_PATH_INVALID')
    # Validate both the execution architecture and the immutable length before copying.
    if source.stat().st_size != artifact['bytes']:
        raise ValueError('NATIVE_ARTIFACT_SIZE_INVALID')
    with source.open('rb') as stream:
        header = stream.read(20)
        if len(header) != 20 or header[:7] != b'\x7fELF\x02\x01\x01' or header[18:20] != b'\x3e\x00':
            raise ValueError('NATIVE_ARTIFACT_ELF_INVALID')
        stream.seek(0)
        descriptor = os.open(destination/name, os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW, 0o600)
        with os.fdopen(descriptor, 'wb') as output:
            remaining = artifact['bytes']
            while remaining:
                chunk = stream.read(min(65536, remaining))
                if not chunk:
                    raise ValueError('NATIVE_ARCHIVE_TRUNCATED')
                output.write(chunk)
                remaining -= len(chunk)
            if stream.read(1):
                raise ValueError('NATIVE_ARTIFACT_SIZE_INVALID')
            output.flush()
            os.fsync(output.fileno())
            os.fchmod(output.fileno(), 0o755)
