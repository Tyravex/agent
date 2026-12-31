"""Keep Necesse's flat server configuration and allocated UDP port consistent."""
import re


def configure_necesse(recipe, base):
    primary = os.environ.get('TYRAVEX_GAME_HOST_PORT', '')
    world = os.environ.get('WORLD_NAME', 'Tyravex')
    slots = os.environ.get('MAX_PLAYERS', '8')
    pause = os.environ.get('PAUSE_WHEN_EMPTY', 'true')
    if (not re.fullmatch(r'[0-9]+', primary) or not 1024 <= int(primary) <= 65535
            or not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}', world)
            or not re.fullmatch(r'[0-9]+', slots) or not 1 <= int(slots) <= 32
            or pause not in ('true', 'false')):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    managed = {'port': primary, 'slots': slots, 'pausewhenempty': pause, 'zipsaves': 'true'}

    def update(previous):
        raw = previous.decode('utf-8-sig', errors='strict').replace('\r\n', '\n') if previous else 'SERVER = {\n}\n'
        if any((ord(char) < 32 and char not in '\n\t') or char in '\x7f\x85\u2028\u2029' for char in raw):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        state = 'before'
        seen = set()
        lines = []
        for line in raw.split('\n'):
            stripped = line.strip()
            if not stripped or stripped.startswith('//'):
                lines.append(line)
                continue
            if state == 'before' and re.fullmatch(r'SERVER\s*=\s*\{', stripped):
                lines.append('SERVER = {');state = 'inside';continue
            if state == 'inside' and stripped == '}':
                for key, value in [('password', ''), ('maxClientLatencySeconds', '30'), ('language', 'en')]:
                    if key.casefold() not in seen:
                        lines.append('\t' + key + ' = ' + value + ',')
                if 'logging' not in seen:
                    lines.append('\tlogging = true,')
                lines.extend(['\tport = ' + primary + ',', '\tslots = ' + slots + ',',
                    '\tpauseWhenEmpty = ' + pause + ',', '\tzipSaves = true'])
                lines.append('}');state = 'after';continue
            match = re.fullmatch(r'([A-Za-z][A-Za-z0-9_]*)\s*=\s*(.*)', stripped) if state == 'inside' else None
            if not match or match[1].casefold() in seen:
                raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            seen.add(match[1].casefold())
            value = match[2].split('//', 1)[0].strip().removesuffix(',').rstrip()
            # Complex/nested SaveData needs explicit conversion. Preserve ordinary
            # owner fields, including a join password, without reinterpreting them.
            if any(char in value for char in '{}[](),"'):
                raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            if match[1].casefold() not in managed:
                comment = ' //' + match[2].split('//', 1)[1] if '//' in match[2] else ''
                lines.append('\t' + match[1] + ' = ' + value + ',' + comment)
        if state != 'after':
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        return ('\n'.join(lines).strip() + '\n').encode('utf-8')

    # Mode 0600 also protects owner join passwords stored in the application's file.
    _managed_file(base, ['cfg'], 'server.cfg', update)
