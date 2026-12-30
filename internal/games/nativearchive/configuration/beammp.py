"""Use a private working copy of owner TOML; pin network and keep keys out of project files."""
import json
import os
import re
import tomllib


def configure_beammp(base, directory, values, port):
    key = values['AUTH_KEY']
    private = values['LAN_ONLY'] == 'true'
    if (key and not re.fullmatch(r'[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}', key)) or (not private and not key):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    copied = {}

    def owner_config(raw):
        raw = raw or b'[General]\nDebug=false\nInformationPacket=false\nMap="/levels/gridmap_v2/info.json"\nDescription="A Tyravex BeamMP server"\nTags="Freeroam"\nLogChat=false\nAllowGuests=false\n[Misc]\nImScaredOfUpdates=false\nUpdateReminderTime="30s"\n'
        parsed = tomllib.loads(raw.decode('utf-8-sig'))
        if not isinstance(parsed.get('General', {}), dict):
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        # A TOML file without General still receives BeamMP's normal setting defaults.
        copied['raw'] = raw.decode('utf-8-sig').encode('utf-8')
        return raw

    _managed_file(directory, [], 'ServerConfig.toml', owner_config)
    _managed_file(base.parent, ['.native-beammp'], 'ServerConfig.toml', lambda _old: copied['raw'])
    # Environment overrides are documented by BeamMP 3.9.3. CLI --port has final precedence.
    for name in list(os.environ):
        if name.startswith('BEAMMP_'):
            del os.environ[name]
    os.environ.update({
        'BEAMMP_PORT':str(port), 'BEAMMP_IP':'0.0.0.0',
        'BEAMMP_PROVIDER_PORT_ENV':'TYRAVEX_GAME_HOST_PORT',
        'BEAMMP_NAME':values['SERVER_NAME'], 'BEAMMP_MAX_PLAYERS':values['MAX_PLAYERS'],
        'BEAMMP_MAX_CARS':values['MAX_CARS'], 'BEAMMP_PRIVATE':'true' if private else 'false',
        'BEAMMP_RESOURCE_FOLDER':'Resources', 'BEAMMP_PROVIDER_DISABLE_CONFIG':'false',
        # Official private mode permits a placeholder; public discovery requires the owner's key.
        'BEAMMP_AUTH_KEY':key or '00000000-0000-4000-8000-000000000001',
    })
