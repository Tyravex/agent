"""Use a root-owned engine and restore the administrator allocation after owner configuration."""
import re

def launch_srb2(base, values, port):
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}', values['SERVER_NAME']) or not re.fullmatch(r'map[0-9a-z]{2}', values['MAP_NAME']):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    # Reject redirected state paths before the engine reads or writes its own configuration.
    _managed_file(base, ['.srb2'], 'dconfig.cfg', lambda previous: previous)
    _managed_file(base, ['.srb2'], 'adedserv.cfg', lambda previous: previous)
    _managed_file(base, ['.srb2', 'logs'], '.tyravex', lambda _previous: b'')
    os.environ['HOME'] = str(base)
    binary = '/opt/tyravex/srb2/lsrb2d'
    os.execv(binary, [binary, '-home', str(base), '-port', port,
        '+maxplayers', values['MAX_PLAYERS'], '+servername', values['SERVER_NAME'], '+map', values['MAP_NAME']])
