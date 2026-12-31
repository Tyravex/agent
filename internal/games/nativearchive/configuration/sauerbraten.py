"""Reapply allocated sockets after a deliberately restricted owner CubeScript file."""
import hashlib
import re

_SAUER_MANAGED = frozenset(('serverip', 'serverport', 'maxclients', 'serverdesc',
    'adminpass', 'publicserver', 'updatemaster', 'mastername'))
_SAUER_OWNER = frozenset(('serverbotlimit', 'servermotd', 'serverpass', 'serverauth',
    'restrictdemos', 'maxdemos', 'maxdemosize', 'autorecorddemo', 'restrictpausegame',
    'restrictgamespeed', 'lockmaprotation', 'persistteams', 'overtime',
    'regenbluearmour', 'maprotationreset', 'maprotation', 'teamkillkickreset',
    'teamkillkick', 'serveruprate'))
_SAUER_EXEC = 'exec "/app/.native-sauerbraten/managed.cfg"'
_SAUER_TOKENS = re.compile(r'(?:[ \t]+(?:"[^"\r\n]*"|[^ \t"]+))*[ \t]*')


def configure_sauerbraten(base, directory, values, port):
    name = values['SERVER_NAME']
    password = values['ADMIN_PASSWORD']
    if (not name or any(ord(char) < 32 or ord(char) == 127 or char in '\x85\u2028\u2029^"$@;[]()' for char in name)
            or (password and not re.fullmatch(r'[A-Za-z0-9._~+/-]{16,64}', password))
            or values['LAN_ONLY'] not in ('true', 'false')):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def owner(previous):
        # Replace only the exact shipped sample with a small original rotation.
        # Owner scripts are never evaluated by Python, repaired, or silently discarded.
        if not previous or hashlib.sha256(previous).hexdigest() == '32de0c971c7de0fb70ebc9d8a6c4feed29aeeaf94d6535c872f79fd56cf925a8':
            raw = '// Tyravex owner settings\nserverbotlimit 8\nmaprotationreset\nmaprotation "*" "complex douze ot academy"\n'
        else:
            raw = previous.decode('utf-8-sig', errors='strict').replace('\r\n', '\n')
        lines = []
        for line in raw.split('\n'):
            stripped = line.strip(' \t')
            if stripped == _SAUER_EXEC:
                continue
            if not stripped or stripped.startswith('//'):
                lines.append(line)
                continue
            # Blocks, substitutions, aliases and foreign exec can swallow or bypass
            # managed tail commands. Require an explicit conversion instead.
            if any(ord(char) < 32 and char != '\t' or ord(char) == 127 or char in '\x85\u2028\u2029^$@;[]()' for char in line):
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            match = re.fullmatch(r'([A-Za-z][A-Za-z0-9_]*)(.*)', stripped)
            if not match or not _SAUER_TOKENS.fullmatch(match[2]):
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            if match[1] in _SAUER_MANAGED:
                continue
            if match[1] not in _SAUER_OWNER:
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            lines.append(line)
        return ('\n'.join(lines).rstrip() + '\n' + _SAUER_EXEC + '\n').encode('utf-8')

    # Validate the complete owner file before replacing either file. Both writers
    # reject links/FIFOs and anchor atomic renames to a non-following descriptor.
    _managed_file(directory, [], 'server-init.cfg', owner)
    managed = ('serverip "0.0.0.0"\nserverport ' + port + '\nmaxclients ' + values['MAX_PLAYERS']
        + '\nserverdesc "' + name + '"\nadminpass "' + password
        + '"\npublicserver 1\nmastername "master.sauerbraten.org"\nupdatemaster '
        + ('0' if values['LAN_ONLY'] == 'true' else '1') + '\n')
    _managed_file(base.parent, ['.native-sauerbraten'], 'managed.cfg', lambda _old: managed.encode('utf-8'))
