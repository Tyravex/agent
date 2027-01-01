"""Apply bounded HumanitZ scalars without replacing owner world and moderation data."""
import re
import secrets
import stat


def _humanitz_reference(base):
    # Read the installed vendor reference as data; never execute its launcher.
    root = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        directory = os.open('HumanitZServer', os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=root)
    finally:
        os.close(root)
    try:
        descriptor = os.open('REF_GameServerSettings.ini', os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
        with os.fdopen(descriptor, 'rb') as stream:
            metadata = os.fstat(stream.fileno())
            if not stat.S_ISREG(metadata.st_mode) or metadata.st_size > 131072:
                raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            raw = stream.read(131073)
        if not raw or len(raw) > 131072:
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        return raw
    finally:
        os.close(directory)


def configure_humanitz(recipe, base):
    name = os.environ.get('SERVER_NAME', 'Tyravex HumanitZ')
    slots, tick = os.environ.get('MAX_PLAYERS', '8'), os.environ.get('MAX_TICK_RATE', '30')
    port = os.environ.get('TYRAVEX_GAME_HOST_PORT', '')
    join, administrator = os.environ.get('JOIN_PASSWORD', ''), os.environ.get('ADMIN_PASSWORD', '')
    world, mode = os.environ.get('SAVE_NAME', ''), os.environ.get('SERVER_MODE', 'pve')
    secret_pattern = r'[A-Za-z0-9._~+/-]{12,64}'
    def valid_world(value):
        return re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}', value) is not None
    if (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}', name) is None
            or re.fullmatch(r'[0-9]+', slots) is None or not 1 <= int(slots) <= 16
            or re.fullmatch(r'[0-9]+', tick) is None or not 20 <= int(tick) <= 60
            or re.fullmatch(r'[0-9]+', port) is None or not 1024 <= int(port) <= 65534
            or (join and re.fullmatch(secret_pattern, join) is None)
            or (administrator and re.fullmatch(secret_pattern, administrator) is None)
            or (world and not valid_world(world)) or mode not in ('pve', 'pvp')):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    os.umask(0o077)
    def host(values):
        previous = {}
        for key, value in values.get('host settings', []):
            normalized = key.casefold()
            if normalized in ('adminpass', 'savename'):
                if normalized in previous:
                    raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
                previous[normalized] = value[1:-1] if len(value) >= 2 and value[0] == value[-1] == '"' else value
        chosen = world or previous.get('savename', 'DedicatedSaveMP')
        if not valid_world(chosen):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        password = previous.get('adminpass', '')
        password = administrator or (password if re.fullmatch(secret_pattern, password) else secrets.token_urlsafe(32))
        # RCON is deliberately not exposed. Ports remain compiled command-line allocations.
        return {'Host Settings': {'ServerName': '"'+name+'"', 'Password': '"'+join+'"',
                'AdminPass': '"'+password+'"', 'SaveName': '"'+chosen+'"', 'MaxPlayers': slots, 'RCONEnabled': 'false'},
                'World Settings': {'PVP': 'true' if mode == 'pvp' else 'false', 'Voip': 'false'}}
    _managed_unreal_ini(base, ['HumanitZServer'], 'GameServerSettings.ini', host, seed=_humanitz_reference(base))
    _managed_unreal_ini(base, ['HumanitZServer', 'Saved', 'Config', 'LinuxServer'], 'Engine.ini',
                        lambda _values: {'SystemSettings': {'t.MaxFPS': tick}})
