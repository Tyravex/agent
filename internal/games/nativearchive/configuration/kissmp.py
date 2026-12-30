"""Preserve owner KissMP settings while enforcing the panel allocation at each start."""
import json
import secrets


def configure_kissmp(base, directory, values, port):
    def unique_object(pairs):
        result = {}
        for name, value in pairs:
            if name in result:
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            result[name] = value
        return result

    def reject_constant(_value):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def configure(previous):
        settings = json.loads(previous.decode('utf-8'), object_pairs_hook=unique_object, parse_constant=reject_constant) if previous else {}
        if not isinstance(settings, dict):
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        settings.setdefault('server_identifier', secrets.token_hex(16))
        settings.setdefault('description', 'A Tyravex KissMP server')
        settings.setdefault('map', '/levels/smallgrid/info.json')
        settings.setdefault('tickrate', 60)
        settings.setdefault('max_vehicles_per_client', 3)
        settings.setdefault('require_scripts', False)
        settings.update(server_name=values['SERVER_NAME'], max_players=int(values['MAX_PLAYERS']),
                        port=int(port), upnp_enabled=False, show_in_server_list=values['LAN_ONLY']=='false')
        return (json.dumps(settings, ensure_ascii=False, indent=2, allow_nan=False)+'\n').encode()

    _managed_file(directory, [], 'config.json', configure)
