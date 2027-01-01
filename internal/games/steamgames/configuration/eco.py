"""Pin native Eco allocations without replacing owner world settings or exposing credentials."""
import json
import math
import re
import unicodedata


def eco_settings(values):
    settings = {key: values.get(key, default) for key, default in {
        'SERVER_NAME':'Tyravex Eco', 'WORLD_NAME':'Game', 'MAX_PLAYERS':'8',
        'JOIN_PASSWORD':'', 'SLG_TOKEN':'', 'LAN_ONLY':'false',
        'ADVERTISE_ONLINE':'false', 'TYRAVEX_GAME_HOST_PORT':''}.items()}
    invalid = 'STEAM_GAME_CONFIGURATION_INVALID'
    for key in ('SERVER_NAME', 'JOIN_PASSWORD'):
        value = settings[key]
        if len(value.encode('utf-8')) > 64 or any(unicodedata.category(char)=='Cc' or ord(char) in (8232,8233) for char in value):
            raise ValueError(invalid)
    if not settings['SERVER_NAME'].strip() or settings['SERVER_NAME'].strip() != settings['SERVER_NAME']:
        raise ValueError(invalid)
    if re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}', settings['WORLD_NAME']) is None:
        raise ValueError(invalid)
    for key, low, high in [('MAX_PLAYERS',1,32),('TYRAVEX_GAME_HOST_PORT',1024,65534)]:
        if re.fullmatch(r'[0-9]+', settings[key]) is None or not low <= int(settings[key]) <= high:
            raise ValueError(invalid)
    for key in ('LAN_ONLY','ADVERTISE_ONLINE'):
        if settings[key] not in ('true','false'):
            raise ValueError(invalid)
    token = settings['SLG_TOKEN']
    if len(token) > 512 or any(ord(char) < 33 or ord(char) > 126 for char in token):
        raise ValueError(invalid)
    if settings['LAN_ONLY'] == 'false' and not token:
        raise ValueError(invalid)
    if settings['LAN_ONLY'] == 'true' and settings['ADVERTISE_ONLINE'] == 'true':
        raise ValueError(invalid)
    return settings


def eco_json(raw):
    """Reject ambiguous or excessively nested owner JSON before the native .NET parser sees it."""
    def pairs(items):
        result = {}
        for key,value in items:
            if key in result:
                raise ValueError('duplicate configuration key')
            result[key] = value
        return result
    def constant(_value):
        raise ValueError('non-finite configuration number')
    data = json.loads(raw.decode('utf-8-sig'), object_pairs_hook=pairs, parse_constant=constant) if raw else {}
    if not isinstance(data, dict):
        raise ValueError('invalid configuration object')
    pending = [(data,0)]
    while pending:
        value,depth = pending.pop()
        if depth > 32:
            raise ValueError('configuration nesting limit')
        if isinstance(value,dict):
            pending.extend((item,depth+1) for item in value.values())
        elif isinstance(value,list):
            pending.extend((item,depth+1) for item in value)
        elif isinstance(value,float) and not math.isfinite(value):
            raise ValueError('non-finite configuration number')
    return data


def configure_eco(recipe, base):
    settings = eco_settings(os.environ)
    port = int(settings['TYRAVEX_GAME_HOST_PORT'])
    os.umask(0o077)
    network = {
        'PublicServer':settings['ADVERTISE_ONLINE']=='true', 'Name':settings['SERVER_NAME'],
        'Password':settings['JOIN_PASSWORD'], 'IPAddress':'Any', 'RemoteAddress':'',
        'GameServerPort':port, 'WebServerPort':port+1, 'SteamServerPort':0,
        'RconServerPort':0, 'RconIPAddress':'127.0.0.1', 'RconPassword':'',
        'DefaultSlots':int(settings['MAX_PLAYERS']), 'ReservedSlots':0,
        'MaxUsersLoadingAtSameTime':min(int(settings['MAX_PLAYERS']),4), 'UPnPEnabled':False,
    }
    # Storage identity is a bounded stem. Selecting another save never deletes an existing world.
    storage = {'SaveName':settings['WORLD_NAME'], 'StorageDirectory':'Storage'}
    for name,managed in [('Network',network),('Storage',storage)]:
        def update(raw, managed=managed):
            value = eco_json(raw)
            value.update(managed)
            return (json.dumps(value,ensure_ascii=False,allow_nan=False,indent=2)+'\n').encode('utf-8')
        _managed_file(base,['Configs'],name+'.eco',update)
    for folder in ('.steam-home','.dotnet-bundle'):
        descriptor = os.open(base.parent,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
        try:
            try:os.mkdir(folder,mode=0o700,dir_fd=descriptor)
            except FileExistsError:pass
            child = os.open(folder,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=descriptor)
            os.close(child)
        finally:os.close(descriptor)
    os.environ['DOTNET_BUNDLE_EXTRACT_BASE_DIR'] = str(base.parent/'.dotnet-bundle')
    # Respect the container CPU quota instead of sizing a native thread pool from the whole host.
    os.environ['DOTNET_PROCESSOR_COUNT'] = '2'


def eco_arguments(arguments, values):
    settings = eco_settings(values)
    if settings['LAN_ONLY'] == 'true':
        return [*arguments, '-offline']
    # This argument is created inside the container; Docker CLI/API requests receive only a private env file.
    return [*arguments, '-userToken='+settings['SLG_TOKEN']]
