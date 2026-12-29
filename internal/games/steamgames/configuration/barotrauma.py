"""Preserve Barotrauma settings while enforcing reviewed ports and protected values."""
def configure_barotrauma(recipe, base):
    path = base / 'serversettings.xml'
    try:
        descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except FileNotFoundError:
        root = ET.Element('ServerSettings')
    else:
        with os.fdopen(descriptor, 'rb') as stream:
            if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
                raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
            data = stream.read(131073)
        if len(data) > 131072:
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        text = data.decode('utf-8-sig')
        if '<!DOCTYPE' in text.upper() or '<!ENTITY' in text.upper():
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        root = ET.fromstring(text)
        # The game normalizes its saved root name to lowercase after the first shutdown.
        if root.tag.lower() != 'serversettings':
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
    primary = int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 1024 <= primary <= 65534:
        raise SystemExit('STEAM_GAME_PORT_INVALID')
    fields = {field['name']: os.environ.get(field['name'], field['default']) for field in recipe['variables']}
    # Remove legacy casing so an older serialized value cannot shadow a managed setting.
    managed = {'name', 'servername', 'maxplayers', 'password', 'port', 'queryport', 'enableupnp'}
    for key in list(root.attrib):
        if key.lower() in managed:
            del root.attrib[key]
    root.attrib.update(name=fields['SERVER_NAME'], ServerName=fields['SERVER_NAME'], MaxPlayers=fields['MAX_PLAYERS'], password=fields['SERVER_PASSWORD'], port=str(primary), queryport=str(primary+1), enableupnp='false')
    # Replace atomically; the destination may never redirect the write outside the service volume.
    descriptor, temporary = tempfile.mkstemp(prefix='.tyravex-settings-', dir=base)
    try:
        with os.fdopen(descriptor, 'wb') as stream:
            ET.ElementTree(root).write(stream, encoding='utf-8', xml_declaration=True)
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)
