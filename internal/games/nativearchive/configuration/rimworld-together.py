"""Apply allocated endpoints and private bootstrap credentials without console secret echo."""
import hashlib
import json
import os


def configure_rimworld_together(base, directory, values, port):
    password = values['JOIN_PASSWORD']
    if not values['SERVER_NAME'].strip() or not 12 <= len(password.encode('utf-8')) <= 128:
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def unique(pairs):
        result = {}
        seen = set()
        for key, value in pairs:
            canonical = key.casefold()
            if canonical in seen or any(ord(char) < 32 or ord(char) == 127 for char in key):
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            seen.add(canonical)
            result[key] = value
        return result

    def invalid(_value):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def transform(managed):
        def update(previous):
            settings = json.loads(previous.decode('utf-8'), object_pairs_hook=unique, parse_constant=invalid) if previous else {}
            if not isinstance(settings, dict):
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            names = {key.casefold() for key in managed}
            settings = {key: value for key, value in settings.items() if key.casefold() not in names}
            settings.update(managed)
            return (json.dumps(settings, ensure_ascii=False, indent=2, allow_nan=False)+'\n').encode('utf-8')
        return update

    # This is the vendor password-file format verified against setpassword on the
    # pinned release. Writing it before listen avoids printing a secret on stdin.
    digest = hashlib.sha256(password.encode('utf-8')).hexdigest().upper()
    _managed_file(directory, ['Configs'], 'PasswordConfig.bin', transform({'File': {'HashedPassword': digest}}))
    _managed_file(directory, ['Configs'], 'ServerConfig.json', transform({
        'Name': values['SERVER_NAME'], 'IP': '0.0.0.0', 'Port': int(port),
        'MaxPlayers': int(values['MAX_PLAYERS']), 'UseUPnP': False,
        'EnableServerBrowser': False, 'EnableServerTelemetry': False}))
    # Global market sharing is opt-in owner policy; this profile keeps it local.
    _managed_file(directory, ['Configs', 'Actions'], 'Market.json', transform({'UseGlobalServer': False}))
    # The self-contained .NET bundle requires an executable private extraction
    # directory; retain the container's existing noexec policy on /tmp.
    _managed_file(base.parent, ['.native-rimworld-together', 'bundle'], '.tyravex', lambda _old: b'')
    os.environ['DOTNET_BUNDLE_EXTRACT_BASE_DIR'] = str(base.parent/'.native-rimworld-together/bundle')
