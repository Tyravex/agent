"""Preserve owner JSON while enforcing the allocated open.mp listener and safe defaults."""
import json
import os
import re


def configure_openmp(directory, values, port):
    name = values['SERVER_NAME']
    if (not re.fullmatch(r'[0-9]{1,5}', port) or not 1024 <= int(port) <= 65535 or
            any(ord(c) < 32 or ord(c) == 127 for c in name) or len(name.encode()) > 64):
        raise ValueError('NATIVE_OPENMP_CONFIGURATION_INVALID')
    # LegacyConfig can load a second configuration source; require an explicit conversion
    # rather than silently accepting a competing owner port or executing legacy directives.
    if os.path.lexists(directory/'server.cfg'):
        raise ValueError('NATIVE_OPENMP_LEGACY_CONFIGURATION_UNSUPPORTED')

    def unique_object(pairs):
        result = {}
        for key, value in pairs:
            if key in result or '.' in key or any(ord(c) < 32 or ord(c) == 127 for c in key):
                raise ValueError('NATIVE_OPENMP_CONFIGURATION_INVALID')
            result[key] = value
        return result

    def invalid_constant(_value):
        raise ValueError('NATIVE_OPENMP_CONFIGURATION_INVALID')

    def update(previous):
        settings = json.loads(previous.decode('utf-8-sig'), object_pairs_hook=unique_object,
                              parse_constant=invalid_constant) if previous else {}
        if not isinstance(settings, dict):
            raise ValueError('NATIVE_OPENMP_CONFIGURATION_INVALID')
        for section in ['network', 'artwork', 'rcon', 'logging', 'pawn']:
            if section in settings and not isinstance(settings[section], dict):
                raise ValueError('NATIVE_OPENMP_CONFIGURATION_INVALID')
            settings.setdefault(section, {})
        settings.update(name=name, max_players=int(values['MAX_PLAYERS']),
                        announce=values['LAN_ONLY']=='false', enable_query=True)
        settings['network'].update(port=int(port), bind='0.0.0.0', public_addr='', http_threads=1)
        # This Egg allocates exactly one UDP socket. Custom-model HTTP and network RCON
        # stay disabled; authenticated panel stdin remains available for administration.
        settings['artwork']['enable'] = False
        settings['rcon']['enable'] = False
        settings['logging']['file'] = ''
        settings['pawn'].setdefault('main_scripts', ['gungame 1'])
        return (json.dumps(settings, ensure_ascii=True, indent=2, allow_nan=False)+'\n').encode()

    _managed_file(directory, [], 'config.json', update)
