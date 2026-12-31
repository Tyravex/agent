"""Keep the panel allocation authoritative and joining passwords outside process arguments."""
import os, re

def configure_openra(base,values,port):
    if (values['GAME_MOD'] not in ('ra','cnc','d2k')
            or re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',values['SERVER_NAME']) is None
            or values['ADVERTISE_ONLINE'] not in ('true','false')
            or values['ENABLE_SINGLEPLAYER'] not in ('true','false')
            or (values['JOIN_PASSWORD'] and re.fullmatch(r'[A-Za-z0-9._~+/-]{12,64}',values['JOIN_PASSWORD']) is None)):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    # This application-owned MiniYAML file contains only a constrained scalar.
    # No general YAML parser or owner-supplied path is needed for the secret.
    _managed_file(base.parent,['.native-openra',values['GAME_MOD']],'settings.yaml',
        lambda _old:('Server:\n\tPassword: '+values['JOIN_PASSWORD']+'\n').encode())
    os.umask(0o077)
