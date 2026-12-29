"""Apply managed Craftopia settings without replacing an existing world selection."""
def configure_craftopia(recipe, base):
    path = base / 'ServerSetting.ini'
    config = configparser.ConfigParser(interpolation=None, strict=True)
    config.optionxform = str
    try:
        descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except FileNotFoundError:
        pass
    else:
        with os.fdopen(descriptor, 'rb') as stream:
            if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
                raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
            data = stream.read(131073)
        if len(data) > 131072:
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        config.read_string(data.decode('utf-8-sig'))
    # INI names are case-insensitive in the game. Reject ambiguous sections instead of shadowing them.
    if config.defaults():
        raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
    sections = {name.lower():name for name in ['GameWorld','Host','Graphics','Save']}
    for section in list(config.sections()):
        canonical = sections.get(section.lower())
        if canonical and canonical != section:
            if config.has_section(canonical):
                raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
            config.add_section(canonical)
            for key, value in config.items(section):
                config.set(canonical, key, value)
            config.remove_section(section)
    primary = int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 1024 <= primary <= 65535:
        raise SystemExit('STEAM_GAME_PORT_INVALID')
    # Use the installed game's own defaults for optional sections; do not redistribute a third-party template.
    template = configparser.ConfigParser(interpolation=None, strict=True)
    template.optionxform = str
    try:
        descriptor = os.open(base / 'DefaultServerSetting.ini', os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except FileNotFoundError:
        pass
    else:
        with os.fdopen(descriptor, 'rb') as stream:
            if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
                raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
            data = stream.read(131073)
        if len(data) > 131072:
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        template.read_string(data.decode('utf-8-sig'))
        if template.defaults():
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        for section in template.sections():
            if not config.has_section(section):
                config.add_section(section)
            for key, value in template.items(section):
                if not config.has_option(section, key):
                    config.set(section, key, value)
    defaults = {'GameWorld': {'name':'Tyravex', 'difficulty':'1', 'gameMode':'1'},
                'Host': {'usePassword':'0', 'serverPassword':'00000000'},
                'Graphics': {'vSyncCount':'0', 'maxFPS':'30', 'grassBend':'0', 'clothSimOption':'2'},
                'Save': {'autoSaveSec':'300', 'autoSavePerHour':'1'}}
    for section, fields in defaults.items():
        if not config.has_section(section):
            config.add_section(section)
        for key, value in fields.items():
            if not config.has_option(section, key):
                config.set(section, key, value)
    # Keep the existing world selection; the panel owns transport and persistent save placement.
    managed = {'port':str(primary), 'bindAddress':'0.0.0.0', 'isUseSteamLobby':'0',
               'maxPlayerNumber':os.environ.get('MAX_PLAYERS', '7')}
    for key in list(config['Host']):
        if key.lower() in {field.lower() for field in managed}:
            config.remove_option('Host', key)
    for key, value in managed.items():
        config.set('Host', key, value)
    for key in list(config['Save']):
        if key.lower() == 'savepath':
            config.remove_option('Save', key)
    config.set('Save', 'savePath', 'DedicatedServerSave/')
    descriptor, temporary = tempfile.mkstemp(prefix='.tyravex-settings-', dir=base)
    try:
        with os.fdopen(descriptor, 'w', encoding='utf-8', newline='\n') as stream:
            config.write(stream, space_around_delimiters=False)
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)
