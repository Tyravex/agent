"""Expand only reviewed argument placeholders and replace this process with the native server."""
import json, os, pathlib, re, sys

recipe = json.loads(sys.argv[1])
# Steam/native middleware requires a nonempty identity. Never reuse the image builder's machine ID.
import uuid, stat
machine_identity = pathlib.Path('/app/.machine-id')
try:
    descriptor = os.open(machine_identity, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
except FileExistsError:
    descriptor = None
if descriptor is not None:
    with os.fdopen(descriptor, 'w') as stream:
        stream.write(uuid.uuid4().hex + '\n')
        stream.flush()
        os.fsync(stream.fileno())
descriptor = os.open(machine_identity, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
with os.fdopen(descriptor, 'rb') as stream:
    metadata = os.fstat(stream.fileno())
    if not stat.S_ISREG(metadata.st_mode) or not re.fullmatch(rb'[a-f0-9]{32}\n', stream.read(64)):
        raise SystemExit('STEAM_GAME_IDENTITY_INVALID')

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
    if kind == 'profile':
        selected = recipe.get('selectedProfile') or next(iter(recipe.get('profiles', [])), {}).get('id')
        if name != 'id' or not any(p['id'] == selected for p in recipe.get('profiles', [])):
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        return selected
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

arguments = [re.sub(r'\{\{(env|port|profile):([A-Za-z0-9_-]+)\}\}', substitute, value) for value in recipe['args']]
os.environ['HOME'] = '/app/.steam-home'
# GoldSrc bundles its matching Steam client ABI; newer SteamCMD libraries are only a fallback.
if recipe.get('libraryDirectories'):
    # Source engine libraries ship beside the game. Resolve each reviewed directory inside its volume.
    libraries = [(base / relative).resolve() for relative in recipe['libraryDirectories']]
    if any(not directory.is_relative_to(base) for directory in libraries):
        raise SystemExit('STEAM_GAME_BINARY_INVALID')
    os.environ['LD_LIBRARY_PATH'] = ':'.join([str(directory) for directory in libraries] + [str(base), '/app/.steam-home/.steam/sdk64', '/app/.steam-home/.steam/sdk32'])
elif recipe['id'] == 'svencoop' and recipe['appId'] == 276060:
    # The matching vendor Steam ABI is retained; maintained OS cURL has explicit lookup precedence.
    os.environ['SteamAppId'] = '225840'
    os.environ['SteamGameId'] = '225840'
    os.environ['LD_LIBRARY_PATH'] = '/usr/lib/i386-linux-gnu:/lib/i386-linux-gnu:' + str(base)
elif recipe.get('steamMod') == 'cstrike':
    os.environ['LD_LIBRARY_PATH'] = str(base) + ':/app/.steam-home/.steam/sdk32'
else:
    os.environ['LD_LIBRARY_PATH'] = '/app/.steam-home/.steam/sdk64:/app/.steam-home/.steam/sdk32:' + str(base) + ':' + str(binary.parent)
os.chdir(directory)
# execv preserves signal delivery and never invokes a shell with user-provided arguments.
if recipe.get('configuration') == 'rust':
    launch_rust(binary, arguments)
if recipe['id'] == 'jc3mp':
    raise SystemExit(supervise_application(binary, arguments, stop_command=b'quit', stop_aliases=(b'exit',), signal_command=b'quit'))
if recipe['id'] == 'eco':
    raise SystemExit(launch_eco(binary, arguments, os.environ))
if recipe['id'] == 'satisfactory':
    raise SystemExit(launch_satisfactory(binary, arguments, base))
if recipe['id'] == 'renown':
    try:
        code = launch_renown(binary, arguments, base)
    except Exception:
        raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID') from None
    raise SystemExit(code)
os.execv(str(binary), [str(binary)] + arguments)
