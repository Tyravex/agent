"""Preserve owner lobby rules while keeping auxiliary integrations disabled."""
import configparser
import io
import os


def configure_clone_hero(base, directory, values, port):
    name = values['SERVER_NAME']
    if not name.strip() or any(ord(char) < 32 or ord(char) == 127 or char in '\x85\u2028\u2029' for char in name):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def update(previous):
        config = configparser.RawConfigParser(interpolation=None, strict=True)
        if previous:
            config.read_string(previous.decode('utf-8-sig'))
        # The native parser is case-insensitive. Reject ambiguous case-only sections
        # instead of leaving a second section capable of overriding managed values.
        sections = {}
        for section in config.sections():
            key = section.casefold()
            if key in sections:
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            sections[key] = section
        for key in ['online', 'redis', 'udpevents']:
            if key not in sections:
                config.add_section(key)
                sections[key] = key
        for section,key,value in [
            ('online','maxplayers',values['MAX_PLAYERS']),
            ('online','maxspectators',values['MAX_SPECTATORS']),
            ('redis','redis_enable','0'),('udpevents','udp_events_enable','0'),
        ]:
            config.set(sections[section],key,value)
        output = io.StringIO();config.write(output)
        return output.getvalue().encode('utf-8')

    # CLI allocation is authoritative; never use --defaults, which ignores the
    # explicit bind/port in the pinned server. The game has no operator stdin loop.
    _managed_file(directory, [], 'settings.ini', update)
    _managed_file(base.parent, ['.native-clone-hero', 'bundle'], '.tyravex', lambda _old: b'')
    os.environ['DOTNET_BUNDLE_EXTRACT_BASE_DIR'] = str(base.parent/'.native-clone-hero/bundle')
