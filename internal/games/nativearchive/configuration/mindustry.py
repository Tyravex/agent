"""Preserve opaque Arc settings records while removing owner startup-command overrides."""
import struct
import zlib


def sanitize_mindustry_settings(previous, port):
    # Arc's small typed record format is data, never deserialized executable Java objects.
    data = previous
    if data[:2] in (b'\x78\x01', b'\x78\x5e', b'\x78\x9c', b'\x78\xda'):
        inflater = zlib.decompressobj()
        data = inflater.decompress(data, 131073)
        if not inflater.eof or inflater.unused_data or len(data) > 131072:
            raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
    offset = 0

    def take(size):
        nonlocal offset
        if size < 0 or offset + size > len(data):
            raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
        result = data[offset:offset+size]
        offset += size
        return result

    def utf():
        return take(struct.unpack('>H', take(2))[0])

    records, seen = [], set()
    if data:
        count = struct.unpack('>i', take(4))[0]
        if not 1 <= count <= 4096:
            raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
        for _ in range(count):
            start = offset
            key = utf()
            # Java modified UTF-8 accepts some overlong spellings. Reject those so an encoded
            # ASCII key cannot bypass the managed startCommands/port replacement.
            try:
                normalized = key.replace(b'\xc0\x80', b'\x00').decode('utf-8', errors='surrogatepass')
            except UnicodeError:
                raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
            if any(ord(c) < 32 or ord(c) == 127 for c in normalized):
                raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
            if not key or key in seen:
                raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
            seen.add(key)
            kind = take(1)[0]
            if kind in (0, 1, 2, 3):
                take({0:1, 1:4, 2:8, 3:4}[kind])
            elif kind == 4:
                utf()
            elif kind == 5:
                take(struct.unpack('>i', take(4))[0])
            else:
                raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
            if key not in (b'startCommands', b'port'):
                records.append(data[start:offset])
        if offset != len(data):
            raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
    records.extend([b'\x00\x0dstartCommands\x04\x00\x00', b'\x00\x04port\x01'+struct.pack('>i', int(port))])
    result = struct.pack('>i', len(records)) + b''.join(records)
    if len(result) > 131072:
        raise ValueError('NATIVE_MINDUSTRY_SETTINGS_INVALID')
    return result


def configure_mindustry(directory, values, port):
    if any(ord(c) < 32 or ord(c) == 127 or c == ',' for c in values['SERVER_NAME']):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    sanitized = {}
    def settings(previous):
        sanitized['data'] = sanitize_mindustry_settings(previous, port)
        return sanitized['data']
    _managed_file(directory, ['config'], 'settings.bin', settings)
    # The game's automatic fallback must not restore an unsafe startCommands record.
    _managed_file(directory, ['config'], 'settings_backup.bin', lambda _old: sanitized['data'])
    _managed_file(directory, ['config', 'saves'], '.tyravex-managed', lambda _old: b'')
    import os, stat
    descriptor = os.open(directory/'config'/'saves', os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        try:
            saved = os.open('tyravex.msav', os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=descriptor)
        except FileNotFoundError:
            return 'host'
        try:
            metadata = os.fstat(saved)
            if not stat.S_ISREG(metadata.st_mode) or not 1 <= metadata.st_size <= 256*1024*1024:
                raise ValueError('NATIVE_MINDUSTRY_SAVE_INVALID')
        finally:
            os.close(saved)
        # A corrupt existing world is left in place for recovery; never silently host a new one.
        return 'load tyravex'
    finally:
        os.close(descriptor)
