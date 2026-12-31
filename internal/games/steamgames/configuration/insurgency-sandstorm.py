"""Keep owner gameplay settings while managing one tested stock Checkpoint server."""

def configure_sandstorm(recipe, base):
    name = os.environ.get('SERVER_NAME', 'Tyravex Sandstorm')
    slots = os.environ.get('MAX_PLAYERS', '8')
    port = os.environ.get('TYRAVEX_GAME_HOST_PORT', '')
    if (not name.strip() or len(name.encode('utf-8')) > 64
            or any(ord(c) < 32 or ord(c) in (127,133,0x2028,0x2029) for c in name)
            or not slots.isascii() or not slots.isdigit() or not 1 <= int(slots) <= 8
            or not port.isascii() or not port.isdigit() or not 1024 <= int(port) <= 65534):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    components = ['Insurgency','Saved','Config','LinuxServer']

    def game(parser):
        _managed_section(parser, '/Script/Insurgency.INSGameMode')['ServerHostname'] = name
        # RCON is deliberately unavailable in this initial output-only profile.
        # Removing stale passwords avoids retaining factory or owner credentials
        # in a disabled management endpoint. Do not silently enable remote RCON.
        section = _managed_section(parser, 'Rcon')
        for key in list(section):
            if key.casefold() in ('password','listenport'): del section[key]
        section['bEnabled'] = 'False';section['bAllowConsoleCommands'] = 'False'

    def engine(parser):
        _managed_section(parser, 'OnlineSubsystem')['bHasVoiceEnabled'] = 'False'
        _managed_section(parser, 'Voice')['bEnabled'] = 'False'
        # Current vendor SDK logs include backend session context. Disable those
        # categories in both persisted configuration and trusted startup args.
        # Native game/engine errors remain visible; no blanket stderr filtering.
        logging = _managed_section(parser, 'Core.Log')
        for category in ['LogPros','LogRedstoneSocket','LogVOIP','LogRedstoneVoiceChat','LogRedstoneVoiceChatLib']:
            logging[category] = 'off'
        # Reapply both ports in the game config as well as immutable launch args.
        _managed_section(parser, 'URL')['Port'] = port
        _managed_section(parser, 'OnlineSubsystemSteam')['GameServerQueryPort'] = str(int(port)+1)

    _managed_ini(base, components, 'Game.ini', game)
    _managed_ini(base, components, 'Engine.ini', engine)
