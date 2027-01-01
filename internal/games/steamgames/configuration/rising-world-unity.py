"""Pin Rising World network settings while retaining the owner's existing world and rules."""
import re


def configure_rising_world(recipe, base):
    invalid = 'STEAM_GAME_CONFIGURATION_INVALID'
    name = os.environ.get('SERVER_NAME', 'Tyravex Rising World')
    port, slots = os.environ.get('TYRAVEX_GAME_HOST_PORT', ''), os.environ.get('MAX_PLAYERS', '8')
    password, mode = os.environ.get('JOIN_PASSWORD', ''), os.environ.get('SERVER_MODE', 'pve')
    world, seed = os.environ.get('WORLD_NAME', ''), os.environ.get('WORLD_SEED', '')
    def integer(value, low, high):
        return re.fullmatch(r'[0-9]+', value) is not None and low <= int(value) <= high
    def world_name(value):
        # The native properties parser trims whitespace before choosing the world directory.
        return value == value.strip() and re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 _-]{0,31}', value) is not None
    if (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}', name) is None
            or not integer(port, 1025, 65535) or not integer(slots, 1, 16)
            or password and re.fullmatch(r'[A-Za-z0-9._~+/-]{12,64}', password) is None
            or mode not in ('pve', 'pvp') or world and not world_name(world)
            or seed and not integer(seed, 0, 2147483647)):
        raise ValueError(invalid)
    os.umask(0o077)
    def update(previous):
        raw = previous.decode('utf-8-sig', errors='strict').replace('\r\n', '\n')
        if any((ord(c) < 32 and c not in '\n\t') or c in '\x7f\x85\u2028\u2029' for c in raw):
            raise ValueError(invalid)
        lines, values = [], {}
        for line in raw.splitlines():
            stripped = line.strip()
            if not stripped or stripped.startswith(('#', '!')):
                lines.append((None, line)); continue
            match = re.fullmatch(r'([A-Za-z][A-Za-z0-9_]*)\s*=\s*(.*)', stripped)
            if match is None or match[1].casefold() in values or '\\' in line:
                raise ValueError(invalid)
            key, value = match[1], match[2]
            values[key.casefold()] = (key, value); lines.append((key.casefold(), line))
        selected_world = world or values.get('world_name', ('', 'Tyravex'))[1]
        selected_seed = seed or values.get('world_seed', ('', ''))[1]
        if not world_name(selected_world) or selected_seed and not integer(selected_seed, 0, 2147483647):
            raise ValueError(invalid)
        managed = {'Server_Name': name, 'Server_Password': password, 'Server_Port': port,
                   'Settings_MaxPlayers': slots, 'Settings_PvP': 'True' if mode == 'pvp' else 'False',
                   'World_Name': selected_world, 'World_Seed': selected_seed,
                   'World_SaveWorld': 'True', 'World_CreateBackupBeforeConversion': 'True',
                   'Server_IP': '', 'Server_Visible': 'False', 'Server_Framerate': '30',
                   'Server_Input': 'False', 'Server_ClearConsole': 'False',
                   'Server_RestartEnabled': 'False', 'Server_WebserverEnabled': 'True',
                   'Server_WebserverExposePlugins': 'False', 'Server_WebserverHeaderCORS': '',
                   'RCON_Enabled': 'False', 'RCON_Password': ''}
        # Native plugins are optional owner code, disabled on first installation only.
        for key, default in [('Plugins_Enabled', 'False'), ('World_GameMode', 'Survival'), ('Settings_PauseWhenEmpty', 'True')]:
            if key.casefold() not in values:
                managed[key] = default
        folded = {k.casefold(): (k, v) for k, v in managed.items()}
        output = []
        for key, line in lines:
            if key in folded:
                canonical, value = folded.pop(key)
                output.append(canonical + '=' + value)
            else:
                output.append(line)
        output.extend(k + '=' + v for k, v in folded.values())
        return ('\n'.join(output).rstrip() + '\n').encode('utf-8')
    _managed_file(base, [], 'server.properties', update)
    # Native SQLite and logging must stay inside the service volume, never through links.
    for parts in [('Worlds',), ('Logs',), ('Plugins',)]:
        fd = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            for part in parts:
                try: os.mkdir(part, mode=0o700, dir_fd=fd)
                except FileExistsError: pass
                child = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
                os.close(fd); fd = child
        finally:
            os.close(fd)
    # Existing selected worlds are checked without creating or replacing their database files.
    def check_world(raw):
        match = re.search(rb'^World_Name=([^\r\n]+)$', raw, re.MULTILINE)
        if match is None: raise ValueError(invalid)
        fd = os.open(base / 'Worlds', os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            try: child = os.open(match[1].decode('utf-8'), os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            except FileNotFoundError: child = None
            if child is not None: os.close(child)
        finally: os.close(fd)
        return raw
    _managed_file(base, [], 'server.properties', check_world)
