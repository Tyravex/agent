"""Preserve Cuberite worlds/plugins and repeated INI values while owning network settings."""
import re


def _cuberite_ini(raw, changes):
    # Cuberite permits repeated World/Plugin entries, so a generic INI serializer would lose data.
    lines = [line.rstrip('\r') for line in raw.decode('utf-8-sig').split('\n')]
    if any('\0' in line for line in lines):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    result, current, seen = [], None, set()

    def finish():
        if current in changes:
            result.extend(key+'='+value for key, value in changes[current].items() if value is not None)

    for line in lines:
        header = re.fullmatch(r'\s*\[([^\[\]]+)\]\s*(?:;.*)?', line)
        if line.lstrip().startswith('[') and header is None:
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        if header:
            finish()
            section = header[1].strip().casefold()
            current = next((name for name in changes if name.casefold()==section), None)
            if current is not None:
                if current in seen:
                    raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
                seen.add(current)
            result.append('['+current+']' if current else line)
        elif current and '=' in line and not line.lstrip().startswith(';'):
            key=line.split('=',1)[0].strip().casefold()
            if key not in {name.casefold() for name in changes[current]}:
                result.append(line)
        else:
            result.append(line)
    finish()
    for name, fields in changes.items():
        if name not in seen:
            result.extend(['', '['+name+']'])
            result.extend(key+'='+value for key,value in fields.items() if value is not None)
    return ('\n'.join(result)+'\n').encode('utf-8')


def configure_cuberite(directory, values, port):
    changes = {
        'Server': {'Ports':str(port), 'Port':None, 'PortsIPv6':None,
                   'MaxPlayers':values['MAX_PLAYERS'], 'Description':values['SERVER_NAME'], 'AllowBungeeCord':None},
        'Authentication': {'Authenticate':'1', 'AllowBungeeCord':'0', 'OnlyAllowBungeeCord':'0'},
        'RCON': {'Enabled':'0'},
        'Query': {'Enabled':'0'},
    }
    _managed_file(directory, [], 'settings.ini', lambda old:_cuberite_ini(old,changes))
    _managed_file(directory, [], 'webadmin.ini', lambda old:_cuberite_ini(old,{'WebAdmin':{'Enabled':'0'}}))
