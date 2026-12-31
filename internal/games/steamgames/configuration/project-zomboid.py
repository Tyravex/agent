"""Keep the game's flat INI ports authoritative without replacing owner sandbox files."""
import re

def configure_project_zomboid(recipe, base):
    port = os.environ.get('TYRAVEX_GAME_HOST_PORT', '')
    world = os.environ.get('WORLD_NAME', 'Tyravex')
    password = os.environ.get('ADMIN_PASSWORD', '')
    slots = os.environ.get('MAX_PLAYERS', '8')
    public = os.environ.get('PUBLIC', 'false')
    pause = os.environ.get('PAUSE_WHEN_EMPTY', 'true')
    if (not re.fullmatch(r'[0-9]+', port) or not 1024 <= int(port) <= 65534
            or not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}', world)
            or not 8 <= len(password.encode()) <= 128 or any(c in password for c in '\r\n\0')
            or not re.fullmatch(r'[0-9]+', slots) or not 1 <= int(slots) <= 32
            or public not in ('true', 'false') or pause not in ('true', 'false')):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    managed = {'defaultport': ('DefaultPort', port), 'udpport': ('UDPPort', str(int(port)+1)),
        'upnp': ('UPnP', 'false'), 'rconport': ('RCONPort', '0'),
        'rconpassword': ('RCONPassword', ''), 'maxplayers': ('MaxPlayers', slots),
        'public': ('Public', public), 'pauseempty': ('PauseEmpty', pause)}

    def update(previous):
        raw = previous.decode('utf-8-sig', errors='strict').replace('\r\n', '\n')
        if any((ord(c)<32 and c not in '\n\t') or c in '\x7f\x85\u2028\u2029' for c in raw):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        lines=[];seen=set()
        for line in raw.splitlines():
            stripped=line.strip()
            if not stripped or stripped.startswith('#'):
                lines.append(line);continue
            match=re.fullmatch(r'([A-Za-z][A-Za-z0-9_]*)=(.*)', stripped)
            if not match or match[1].casefold() in seen:
                raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            seen.add(match[1].casefold())
            if match[1].casefold() not in managed:lines.append(line)
        lines.extend(key+'='+value for key,value in managed.values())
        if 'publicname' not in seen:lines.append('PublicName=Tyravex')
        return ('\n'.join(lines).strip()+'\n').encode()

    _managed_file(base, ['data','Server'], world+'.ini', update)
    # SQLite extracts a bundled native library. Keep /tmp noexec and use a
    # private directory inside this service's already executable game volume.
    _managed_file(base, ['data','native-tmp'], '.tyravex-owned', lambda _: b'native-game-temporary-directory\n')
