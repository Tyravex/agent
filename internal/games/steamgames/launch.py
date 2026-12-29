"""Expand only reviewed argument placeholders and replace this process with the native server."""
import json, os, pathlib, re, sys

recipe = json.loads(sys.argv[1])
base = pathlib.Path('/app/project').resolve(strict=True)
binary = (base / recipe['binary']).resolve(strict=True)
directory = (base / recipe['directory']).resolve(strict=True)
if not binary.is_relative_to(base) or not directory.is_relative_to(base) or not binary.is_file():
    raise SystemExit('STEAM_GAME_BINARY_INVALID')

def substitute(match):
    kind, name = match.groups()
    if kind == 'env':
        field = next(field for field in recipe['variables'] if field['name'] == name)
        value = os.environ.get(name, field['default'])
        if len(value.encode()) > field['maxBytes'] or any(c in value for c in '\r\n\0'):
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        return value
    port = next(port for port in recipe['ports'] if port['name'] == name)
    primary = int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    value = primary + port['hostOffset']
    if value < 1024 or value > 65535:
        raise SystemExit('STEAM_GAME_PORT_INVALID')
    return str(value)

try:
    configure_native_game(recipe, base)
except Exception:
    # Parser errors can contain entire secret-bearing lines. Never send them to the service console.
    raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID') from None

arguments = [re.sub(r'\{\{(env|port):([A-Za-z0-9_-]+)\}\}', substitute, value) for value in recipe['args']]
os.environ['HOME'] = '/app/.steam-home'
# GoldSrc bundles its matching Steam client ABI; newer SteamCMD libraries are only a fallback.
if recipe.get('steamMod') == 'cstrike':
    os.environ['LD_LIBRARY_PATH'] = str(base) + ':/app/.steam-home/.steam/sdk32'
else:
    os.environ['LD_LIBRARY_PATH'] = '/app/.steam-home/.steam/sdk64:/app/.steam-home/.steam/sdk32:' + str(base) + ':' + str(binary.parent)
os.chdir(directory)
# execv preserves signal delivery and never invokes a shell with user-provided arguments.
os.execv(str(binary), [str(binary)] + arguments)
