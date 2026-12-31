"""Preserve stock game rules while enforcing one shared TCP/UDP allocation."""
import json


def configure_puck(recipe, base):
    name = os.environ.get('SERVER_NAME', 'Tyravex Puck')
    port = os.environ.get('TYRAVEX_GAME_HOST_PORT', '')
    slots = os.environ.get('MAX_PLAYERS', '12')
    public = os.environ.get('PUBLIC', 'false')
    if (not name.strip() or len(name.encode('utf-8')) > 64
            or any(ord(c) < 32 or ord(c) in (127,133,0x2028,0x2029) for c in name)
            or not port.isascii() or not port.isdigit() or not 1024 <= int(port) <= 65535
            or not slots.isascii() or not slots.isdigit() or not 2 <= int(slots) <= 12
            or public not in ('true','false')):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')

    def pairs(items):
        result={};seen=set()
        for key,value in items:
            if key.casefold() in seen:raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            seen.add(key.casefold());result[key]=value
        return result

    def update(previous):
        data=json.loads(previous.decode('utf-8-sig'),object_pairs_hook=pairs,
            parse_constant=lambda _value: (_ for _ in ()).throw(ValueError('invalid number'))) if previous else {}
        if not isinstance(data,dict):raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        # The vendor logs its configuration verbatim. This first stock profile
        # deliberately has no join-password option and never retains an owner
        # password where it could appear in logs. Extensions require separate review.
        managed={'port':int(port),'name':name,'maxPlayers':int(slots),'password':None,
            'isPublic':public=='true','useVoip':False,'mods':[],
            'gameMode':'public','level':'default'}
        folded={key.casefold() for key in managed}
        data={key:value for key,value in data.items() if key.casefold() not in folded}
        data.update(managed)
        data.setdefault('tickRate',100);data.setdefault('useWhitelist',False)
        data.setdefault('approvalTimeout',8)
        return (json.dumps(data,ensure_ascii=False,allow_nan=False,indent=2)+'\n').encode('utf-8')

    _managed_file(base, [], 'server_config.json', update)
    # Select an initially empty server-volume library, never the vendor music
    # catalog. No audio, songs or client music downloads are added by this adapter.
    _managed_file(base.parent, ['.puck-no-music'], '.tyravex', lambda _previous: b'')
