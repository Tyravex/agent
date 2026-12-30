"""Preserve owner application options while enforcing allocated Impostor game and HTTP endpoints."""
import ipaddress
import json
import os


def configure_impostor(directory, advertised, port):
    ip = ipaddress.ip_address(advertised)
    if ip.version != 4 or ip.is_unspecified or ip.is_multicast or advertised == '255.255.255.255':
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def unique_object(pairs):
        result = {}
        seen = set()
        for key, value in pairs:
            canonical = key.lower()
            # .NET treats keys case-insensitively and colons as nested configuration paths.
            if canonical in seen or ':' in key or '__' in key or any(ord(c) < 32 for c in key):
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            seen.add(canonical)
            result[key] = value
        return result

    def reject_constant(_value):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def update(previous):
        settings = json.loads(previous.decode('utf-8'), object_pairs_hook=unique_object, parse_constant=reject_constant) if previous else {}
        if not isinstance(settings, dict):
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        # A custom Kestrel endpoint or URL list could publish a listener outside the assigned group.
        if any(k.lower() in ('kestrel', 'urls', 'hostingstartupassemblies') for k in settings):
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        canonical = {}
        for name, value in settings.items():
            if name.lower() in ('server', 'httpserver'):
                if not isinstance(value, dict):
                    raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
                managed = {'listenip', 'listenport', 'publicip', 'publicport', 'enabled'}
                value = {k: v for k, v in value.items() if k.lower() not in managed}
                name = 'Server' if name.lower() == 'server' else 'HttpServer'
            canonical[name] = value
        canonical.setdefault('Server', {}).update(PublicIp=advertised, PublicPort=int(port), ListenIp='0.0.0.0', ListenPort=int(port))
        canonical.setdefault('HttpServer', {}).update(Enabled=True, ListenIp='0.0.0.0', ListenPort=int(port))
        return (json.dumps(canonical, ensure_ascii=False, indent=2, allow_nan=False)+'\n').encode()

    _managed_file(directory, [], 'config.json', update)
    # The vendor's documented environment provider has final precedence over JSON and plugin defaults.
    for key, value in {'Server__PublicIp': advertised, 'Server__PublicPort': port,
                       'Server__ListenIp': '0.0.0.0', 'Server__ListenPort': port,
                       'HttpServer__Enabled': 'true', 'HttpServer__ListenIp': '0.0.0.0',
                       'HttpServer__ListenPort': port}.items():
        os.environ['IMPOSTOR_'+key] = value
