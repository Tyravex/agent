"""Preserve native Plains world selection while pinning network and private JSON paths."""
import json
import re


def configure_plains_of_pain(recipe, base):
    name = os.environ.get('SERVER_NAME', 'Tyravex Plains of Pain')
    port, slots = os.environ.get('TYRAVEX_GAME_HOST_PORT', ''), os.environ.get('MAX_PLAYERS', '8')
    password = os.environ.get('JOIN_PASSWORD', '')
    world, seed = os.environ.get('WORLD_ID', ''), os.environ.get('WORLD_SEED', '')
    size, difficulty = os.environ.get('WORLD_SIZE', ''), os.environ.get('DIFFICULTY', '1')
    def integer(value, low, high):
        return re.fullmatch(r'[0-9]+', value) is not None and low <= int(value) <= high
    if (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}', name) is None
            or not integer(port, 1024, 65534) or not integer(slots, 1, 16)
            or password and re.fullmatch(r'[A-Za-z0-9._~+/-]{12,64}', password) is None
            or world and not integer(world, 1, 2147483647)
            or seed and not integer(seed, 0, 2147483647)
            or size not in ('', '11', '21', '31', '41', '51')
            or difficulty not in ('0', '1', '2', '3', '4')):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    os.umask(0o077)
    def unique(pairs):
        result, seen = {}, set()
        for key, value in pairs:
            folded = key.casefold()
            if folded in seen or key.startswith('$') or any(ord(c) < 32 or ord(c) == 127 for c in key):
                raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            seen.add(folded); result[key] = value
        return result
    def invalid_constant(_value):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    def private_directory(components):
        descriptor = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            for component in components:
                try: os.mkdir(component, 0o700, dir_fd=descriptor)
                except FileExistsError: pass
                child = os.open(component, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=descriptor)
                os.close(descriptor); descriptor = child
        finally:
            os.close(descriptor)
    def transform(raw):
        settings = json.loads(raw.decode('utf-8-sig'), object_pairs_hook=unique, parse_constant=invalid_constant) if raw else {}
        if not isinstance(settings, dict):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        fields = ['serverName', 'worldId', 'mapId', 'seed', 'difficulty', 'worldSize', 'port', 'queryPort', 'maxPlayers', 'ttr', 'password', 'userdir', 'namespace']
        canonical = {key.casefold():key for key in fields}
        if any(key.casefold() in canonical and key != canonical[key.casefold()] for key in settings):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        selected_world = int(world) if world else settings.get('worldId', 1)
        selected_seed = int(seed) if seed else settings.get('seed', 777)
        selected_size = int(size) if size else settings.get('worldSize', 11)
        if (type(selected_world) is not int or not 1 <= selected_world <= 2147483647
                or type(selected_seed) is not int or not 0 <= selected_seed <= 2147483647
                or type(selected_size) is not int or selected_size not in (11, 21, 31, 41, 51)
                or type(settings.get('mapId', 1024)) is not int or settings.get('mapId', 1024) != 1024):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        userdir, namespace = settings.get('userdir', 'data/tyravex'), settings.get('namespace', 'main')
        if (not isinstance(userdir, str) or len(userdir) > 128
                or any(re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}', part) is None for part in userdir.split('/'))
                or not isinstance(namespace, str) or re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}', namespace) is None):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        settings.update(serverName=name, port=int(port), queryPort=int(port)+1, maxPlayers=int(slots),
                        worldId=selected_world, mapId=1024, seed=selected_seed, worldSize=selected_size,
                        difficulty=int(difficulty), password=password, userdir=userdir, namespace=namespace, ttr=0)
        # Native logging opens this directory before world initialization creates it.
        # Create it descriptor-by-descriptor and refuse links rather than losing startup logs.
        private_directory(userdir.split('/')+[namespace])
        return (json.dumps(settings, ensure_ascii=True, indent=2, allow_nan=False)+'\n').encode()
    _managed_file(base, ['configs'], 'tyravex.json', transform)
