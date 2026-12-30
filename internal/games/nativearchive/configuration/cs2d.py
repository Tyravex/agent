"""Preserve owner game settings while restoring panel-controlled networking at launch."""
import re


def configure_cs2d(base, directory, values, port):
    # CS2D cfg syntax supports command separators; names cannot introduce another command.
    if any(ord(char) < 32 or ord(char) == 127 or char in '\\";' for char in values['SERVER_NAME']):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    def update(previous):
        raw = previous.decode('utf-8-sig', errors='strict')
        managed = {
            'sv_hostport': port,
            'sv_name': '"' + values['SERVER_NAME'].replace('\\', '\\\\').replace('"', '\\"') + '"',
            'sv_maxplayers': values['MAX_PLAYERS'],
            'sv_lan': '1' if values['LAN_ONLY'] == 'true' else '0',
        }
        lines = [line for line in raw.splitlines()
                 if not any(re.match(r'^\s*' + key + r'(?:\s|$)', line) for key in managed)]
        return ('\n'.join(lines) + '\n' + '\n'.join(key+' '+value for key, value in managed.items())+'\n').encode()
    _managed_file(directory, ['sys'], 'server.cfg', update)
