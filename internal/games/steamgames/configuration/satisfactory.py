"""Validate settings, pin limits, and retain service-owned TLS and API state safely."""
import hashlib
import ipaddress
import json
import re
import subprocess
import tempfile


def satisfactory_settings(values):
    invalid = 'STEAM_GAME_CONFIGURATION_INVALID'
    result = {key: values.get(key, default) for key, default in {
        'SERVER_NAME':'Tyravex Satisfactory', 'WORLD_NAME':'Tyravex',
        'STARTING_LOCATION':'Grass Fields', 'MAX_PLAYERS':'4', 'JOIN_PASSWORD':'',
        'ADMIN_PASSWORD':'', 'TYRAVEX_GAME_HOST_PORT':''}.items()}
    if (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}', result['SERVER_NAME']) is None
            or result['SERVER_NAME'] != result['SERVER_NAME'].strip()
            or re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}', result['WORLD_NAME']) is None
            or result['STARTING_LOCATION'] not in ('Grass Fields', 'Rocky Desert', 'Northern Forest', 'DuneDesert')
            or re.fullmatch(r'[0-9]+', result['MAX_PLAYERS']) is None
            or not 1 <= int(result['MAX_PLAYERS']) <= 4
            or re.fullmatch(r'[0-9]+', result['TYRAVEX_GAME_HOST_PORT']) is None
            or not 1024 <= int(result['TYRAVEX_GAME_HOST_PORT']) <= 65534):
        raise ValueError(invalid)
    for key in ('ADMIN_PASSWORD', 'JOIN_PASSWORD'):
        if key == 'JOIN_PASSWORD' and not result[key]:
            continue
        if re.fullmatch(r'[A-Za-z0-9._~+/-]{12,64}', result[key]) is None:
            raise ValueError(invalid)
    if result['JOIN_PASSWORD'] == result['ADMIN_PASSWORD']:
        raise ValueError(invalid)
    return result


def satisfactory_state(base, replacement=None):
    captured = {}
    def transform(raw):
        value = json.loads(raw) if raw else {}
        if not isinstance(value, dict) or set(value) - {'schemaVersion','token','name','adminDigest','joinDigest','world','stage'}:
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        if value:
            if value.get('schemaVersion') != 1 or re.fullmatch(r'[A-Za-z0-9+/=_-]{8,}\.[a-fA-F0-9]{16,256}', value.get('token','')) is None:
                raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            if value.get('stage') not in ('creating','ready'):
                raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        captured.update(value)
        return json.dumps(replacement if replacement is not None else value).encode()
    _managed_file(base.parent, ['.satisfactory'], 'state.json', transform)
    return replacement if replacement is not None else captured


def satisfactory_certificate(base):
    contents = {}
    # The descriptor-anchored helper rejects symlink/FIFO/oversized targets before generation.
    for name in ('cert_chain.pem', 'private_key.pem'):
        def capture(raw, name=name):
            contents[name] = raw
            return raw
        _managed_file(base, ['FactoryGame','Certificates'], name, capture)
    if bool(contents['cert_chain.pem']) != bool(contents['private_key.pem']):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    if not contents['cert_chain.pem']:
        # Temporary key material is outside the editable project and private from creation.
        with tempfile.TemporaryDirectory(prefix='tls-', dir=base.parent / '.satisfactory') as directory:
            key, cert = pathlib.Path(directory) / 'key.pem', pathlib.Path(directory) / 'cert.pem'
            subprocess.run(['openssl','req','-x509','-newkey','rsa:2048','-sha256','-nodes','-days','365',
                            '-subj','/CN=localhost','-addext','subjectAltName=DNS:localhost,IP:127.0.0.1',
                            '-keyout',str(key),'-out',str(cert)], check=True,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=15)
            contents = {'cert_chain.pem':cert.read_bytes(), 'private_key.pem':key.read_bytes()}
        for name, value in contents.items():
            _managed_file(base, ['FactoryGame','Certificates'], name, lambda _old, value=value:value)
    # Trust is restricted to this service certificate; peer and hostname verification remain on.
    certificate = contents['cert_chain.pem'].decode('ascii')
    SatisfactoryAPI(int(os.environ['TYRAVEX_GAME_HOST_PORT']), certificate)
    return certificate


def configure_satisfactory(recipe, base):
    settings = satisfactory_settings(os.environ)
    os.umask(0o077)
    satisfactory_state(base)
    satisfactory_certificate(base)
    _managed_unreal_ini(base, ['FactoryGame','Saved','Config','LinuxServer'], 'Game.ini',
                        lambda _old: {'/Script/Engine.GameSession':{'MaxPlayers':settings['MAX_PLAYERS']}})
