"""Read the publisher's ordinary discovery response without invoking commands."""
import socket
import struct

DISCOVERY_REQUEST = b"\x0astk-server"


def parse_response(raw):
    if not isinstance(raw, bytes) or not 15 <= len(raw) <= 1024:
        raise ValueError("Invalid STK discovery response")
    version = struct.unpack_from("!I", raw)[0]
    name_length = raw[4]
    offset = 5 + name_length
    if version != 6 or offset + 9 > len(raw):
        raise ValueError("Unsupported STK discovery response")
    name = raw[5:offset].decode("utf-8", errors="strict")
    maximum, current, port, difficulty, mode, password, busy = struct.unpack_from("!BBHBBBB", raw, offset)
    offset += 8
    track_length = raw[offset]
    if (offset + 1 + track_length != len(raw) or not 1 <= maximum <= 20 or current > maximum
            or not 1024 <= port <= 65534 or difficulty > 3 or mode not in (0, 1, 3, 4, 6, 7, 8)
            or password > 1 or busy > 1):
        raise ValueError("Invalid STK discovery fields")
    track = raw[offset + 1:].decode("utf-8", errors="strict")
    if any(ord(char) < 32 for char in name + track):
        raise ValueError("Invalid STK discovery text")
    return {"version": version, "name": name, "maximum": maximum, "current": current,
            "port": port, "difficulty": difficulty, "mode": mode,
            "password": bool(password), "busy": bool(busy), "track": track}


def query(port, timeout=1.0):
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as channel:
        channel.settimeout(timeout)
        channel.sendto(DISCOVERY_REQUEST, ("127.0.0.1", port))
        response, peer = channel.recvfrom(1025)
        if peer != ("127.0.0.1", port):
            raise ValueError("Unexpected STK discovery peer")
    return parse_response(response)
