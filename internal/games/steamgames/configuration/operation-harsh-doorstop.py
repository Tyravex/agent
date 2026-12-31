"""Validate the stock OHD launch boundary without rewriting owner Unreal INI files."""
import re

def configure_ohd(recipe, base):
    name = os.environ.get('SERVER_NAME', 'Tyravex OHD')
    slots = os.environ.get('MAX_PLAYERS', '8')
    port = os.environ.get('TYRAVEX_GAME_HOST_PORT', '')
    # Unreal rebuilds a command line from argv. An argv list alone does not
    # protect against embedded quotes or additional engine flags in a name.
    if (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}', name) is None
            or not slots.isascii() or not slots.isdigit() or not 1 <= int(slots) <= 8
            or not port.isascii() or not port.isdigit() or not 1024 <= int(port) <= 65534):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    # Ports and slots come from trusted startup arguments. INI arrays, map
    # cycles, bans and owner gameplay rules remain byte-for-byte untouched.
