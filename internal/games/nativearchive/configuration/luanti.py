"""Preserve simple owner settings while enforcing the allocated Luanti endpoint."""
import re


def configure_luanti(directory, values, port):
    name = values['SERVER_NAME']
    if (not re.fullmatch(r'[0-9]{1,5}', port) or not 1024 <= int(port) <= 65535 or
            len(name.encode('utf-8')) > 64 or any(ord(char) < 32 or char in '\x7f\x85\u2028\u2029' for char in name) or
            name.strip() == '{' or '"""' in name):
        raise ValueError('NATIVE_LUANTI_CONFIGURATION_INVALID')
    managed = {'port': str(int(port)), 'bind_address': '0.0.0.0', 'enable_ipv6': 'false',
               'server_name': name, 'max_users': str(int(values['MAX_PLAYERS'])),
               'server_announce': 'false' if values['LAN_ONLY'] == 'true' else 'true'}

    def update(previous):
        raw = previous.decode('utf-8-sig', errors='strict') if previous else ''
        raw = raw.replace('\r\n', '\n')
        if any((ord(char) < 32 and char not in '\n\t') or char in '\x7f\x85\u2028\u2029' for char in raw):
            raise ValueError('NATIVE_LUANTI_CONFIGURATION_INVALID')
        lines, seen = [], set()
        for line in raw.splitlines():
            stripped = line.strip()
            if not stripped or stripped.startswith('#'):
                lines.append(line)
                continue
            match = re.fullmatch(r'([A-Za-z0-9_.-]+)\s*=\s*(.*)', stripped)
            # Nested settings and multiline strings need an explicit conversion;
            # never preserve a parser context that could swallow the managed port.
            if not match or match[1] in seen or match[2].strip() == '{' or '"""' in match[2]:
                raise ValueError('NATIVE_LUANTI_CONFIGURATION_INVALID')
            seen.add(match[1])
            if match[1] not in managed:
                lines.append(line)
        if not previous:
            lines += ['num_emerge_threads = 1', 'num_server_threads = 1']
        lines += [key + ' = ' + value for key, value in managed.items()]
        return ('\n'.join(lines) + '\n').encode('utf-8')

    # Descriptor-safe replacement rejects links, FIFOs and oversized owner files.
    _managed_file(directory, [], 'minetest.conf', update)
