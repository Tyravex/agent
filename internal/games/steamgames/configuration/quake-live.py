"""Reconcile flat Quake cvars before startup; server.cfg overrides argv upstream."""
import re


def configure_quake_live(recipe, base):
    primary = os.environ.get('TYRAVEX_GAME_HOST_PORT', '')
    arena = os.environ.get('STARTUP_MAP', 'campgrounds')
    factory = os.environ.get('FACTORY', 'ffa')
    slots = os.environ.get('MAX_PLAYERS', '16')
    mode = os.environ.get('SERVER_TYPE', '1')
    if (not re.fullmatch(r'[0-9]+', primary) or not 1024 <= int(primary) <= 65535
            or arena not in ('campgrounds', 'bloodrun', 'aerowalk', 'overkill')
            or factory not in ('ffa', 'duel', 'ca', 'tdm')
            or not re.fullmatch(r'[0-9]+', slots) or not 2 <= int(slots) <= 32
            or mode not in ('1', '2')):
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    managed = {'net_strict':'1', 'net_ip':'0.0.0.0', 'net_port':primary,
        'zmq_rcon_enable':'0', 'zmq_stats_enable':'0', 'sv_serverType':mode,
        'sv_maxClients':slots, 'sv_master':'1', 'serverstartup':'map '+arena+' '+factory}
    folded = {key.casefold() for key in managed}

    def update(previous):
        raw = previous.decode('utf-8-sig', errors='strict').replace('\r\n', '\n')
        if any((ord(char)<32 and char not in '\n\t') or char in '\x7f\x85\u2028\u2029' for char in raw):
            raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        lines=[];seen=set()
        for line in raw.split('\n'):
            stripped=line.strip()
            if not stripped or stripped.startswith('//'):
                lines.append(line);continue
            # Only ordinary single-line cvar assignments are safe to reconcile.
            # Reject exec/aliases/multi-command text without overwriting the owner file.
            match=re.fullmatch(r'(?i:seta?)\s+([A-Za-z_][A-Za-z0-9_]*)\s+("[^";\\]*"|[^\s";\\]+)\s*(?://[^\r\n]*)?',stripped)
            if not match:raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
            key=match[1].casefold();seen.add(key)
            if key not in folded:lines.append(line)
        while lines and not lines[-1].strip():lines.pop()
        if 'sv_hostname' not in seen:lines.append('set sv_hostname "Tyravex Quake Live"')
        lines.extend('set '+key+' "'+value+'"' for key,value in managed.items())
        return ('\n'.join(lines).strip()+'\n').encode('utf-8')

    # Descriptor-relative atomic replacement protects owner passwords and rejects links/FIFOs.
    _managed_file(base, ['baseq3'], 'server.cfg', update)
