"""Bound and validate the native .lvl structure before upstream can regenerate a failed map."""
import gzip
import struct


def validate_mcgalaxy_level(stream):
    fail = ValueError("NATIVE_MCGALAXY_LEVEL_INVALID")
    try:
        with gzip.GzipFile(fileobj=stream) as compressed:
            data = compressed.read(64 * 1024**2 + 1)
        if len(data) > 64 * 1024**2 or len(data) < 18:
            raise fail
        signature, width, length, height = struct.unpack_from("<4H", data)
        blocks = width * length * height
        if (signature != 1874 or min(width, length, height) < 1
                or max(width, length, height) > 2048 or not 1 <= blocks <= 8 * 1024**2):
            raise fail
        position = 18 + blocks
        if position > len(data):
            raise fail

        def take(size):
            nonlocal position
            if size < 0 or position + size > len(data):
                raise fail
            part = data[position:position + size]
            position += size
            return part

        if position == len(data):
            return
        if take(1) != b"\xbd":
            raise fail
        chunks = ((width + 15) // 16) * ((length + 15) // 16) * ((height + 15) // 16)
        for _ in range(chunks):
            flag = take(1)
            if flag == b"\x01":
                take(4096)
            elif flag != b"\x00":
                raise fail
        seen = set()
        while position < len(data):
            section = take(1)
            if section in seen or section not in (b"\xfc", b"\x51"):
                raise fail
            seen.add(section)
            count = struct.unpack(">i", take(4))[0]
            if section == b"\xfc":
                if not 0 <= count <= min(blocks, 262144):
                    raise fail
                for index, _ in struct.iter_unpack("<iI", take(count * 8)):
                    if not 0 <= index < blocks:
                        raise fail
            else:
                if not 0 <= count <= 1024:
                    raise fail
                for _ in range(count):
                    x1, x2, y1, y2, z1, z2 = struct.unpack(">6H", take(12))
                    if not (x1 <= x2 < width and y1 <= y2 < height and z1 <= z2 < length):
                        raise fail
                    fields = struct.unpack(">i", take(4))[0]
                    if not 0 <= fields <= 256:
                        raise fail
                    for _ in range(fields):
                        size = struct.unpack(">H", take(2))[0]
                        if size > 8192 or "\0" in take(size).decode("utf-8"):
                            raise fail
    except (OSError, EOFError, struct.error, UnicodeError) as error:
        raise fail from error
