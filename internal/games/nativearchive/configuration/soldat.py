"""Preserve owner gameplay settings while restoring the reviewed Soldat allocation."""
import configparser
import io
import re


def configure_soldat(base, directory, values, port):
    # INI text is data; an owner cannot inject another section or network setting.
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}', values['SERVER_NAME']):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    for key in ('ADMIN_PASSWORD', 'JOIN_PASSWORD'):
        value = values[key]
        if (key == 'ADMIN_PASSWORD' or value) and not re.fullmatch(r'[A-Za-z0-9._~+/-]{16,64}', value):
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def update(previous):
        config = configparser.ConfigParser(interpolation=None, strict=True)
        config.optionxform = str
        config.read_string(previous.decode('utf-8-sig', errors='strict'))
        for section in ('NETWORK', 'GAME'):
            if not config.has_section(section):
                config.add_section(section)
        network = config['NETWORK']
        managed = {
            'Port': port,
            'Server_Name': values['SERVER_NAME'],
            'Max_Players': values['MAX_PLAYERS'],
            'Game_Password': values['JOIN_PASSWORD'],
            'Admin_Password': values['ADMIN_PASSWORD'],
            'Lobby_Register': '0' if values['LAN_ONLY'] == 'true' else '1',
            'ASE_Register': '0',
        }
        # Remove case aliases before writing canonical keys; upstream INI lookup is insensitive.
        for key in list(network):
            if key.lower() in {item.lower() for item in managed}:
                del network[key]
        network.update(managed)
        for key in list(config['GAME']):
            if key.lower() == 'gamestyle':
                del config['GAME'][key]
        config['GAME']['GameStyle'] = values['GAME_MODE']
        output = io.StringIO()
        config.write(output, space_around_delimiters=False)
        return output.getvalue().encode('utf-8')

    _managed_file(directory, [], 'soldat.ini', update)
    # These directories are required even when their upstream ZIP entries are empty.
    for components in (['logs'], ['logs', 'kills'], ['anti-cheat']):
        _managed_file(directory, components, '.tyravex', lambda _old: b'')
