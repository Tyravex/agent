"""Preserve block-style owner YAML while reapplying reviewed lobby allocation."""
import json
import re


def _nanolimbo_mapping(lines, indent):
    """Recognize mapping boundaries without evaluating YAML tags, anchors or code."""
    prefix, blocks, current = [], {}, None
    for line in lines:
        if any(ord(char) < 32 for char in line) or '\x7f' in line:
            raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')
        stripped = line.lstrip(' ')
        if not stripped or stripped.startswith('#'):
            (prefix if current is None else blocks[current]).append(line)
            continue
        depth = len(line) - len(stripped)
        if depth < indent:
            raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')
        if depth == indent:
            # Reject quoted/merged root keys and multiple YAML documents rather than
            # allowing an alternate parser interpretation to override managed ports.
            match = re.fullmatch(r'([A-Za-z][A-Za-z0-9_-]*):(?: +(.*))?', stripped)
            if not match or match[1] in blocks:
                raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')
            current = match[1]
            blocks[current] = [line]
        else:
            if current is None:
                raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')
            blocks[current].append(line)
    return prefix, blocks


_NANOLIMBO_DEFAULT_SETTINGS = '''# Original Tyravex standalone lobby defaults.
dimension: THE_END
gameMode: 3
secureProfile: false
playerList:
  enable: false
headerAndFooter:
  enable: false
brandName:
  enable: true
  content: "Tyravex NanoLimbo"
joinMessage:
  enable: false
bossBar:
  enable: false
actionBar:
  enable: false
title:
  enable: false
infoForwarding:
  type: NONE
readTimeout: 30000
debugLevel: 2
netty:
  transportType: NIO
  threads:
    bossGroup: 1
    workerGroup: 2
traffic:
  enable: true
  maxPacketSize: 8192
  interval: 7.0
  maxPacketRate: 500.0
  maxPacketBytesRate: 2048.0
'''


def configure_nanolimbo(directory, values, port):
    name = values['SERVER_NAME']
    maximum = values['MAX_PLAYERS']
    if (not re.fullmatch(r'[0-9]{1,5}', port) or not 1 <= int(port) <= 65535 or
            not re.fullmatch(r'[0-9]{1,3}', maximum) or not 1 <= int(maximum) <= 256 or
            len(name.encode('utf-8')) > 60 or any(ord(char) < 32 or ord(char) == 127 for char in name)):
        raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')

    def update(previous):
        raw = previous.decode('utf-8-sig', errors='strict') if previous else _NANOLIMBO_DEFAULT_SETTINGS
        if any((ord(char) < 32 and char not in '\r\n') or char in '\x7f\x85\u2028\u2029' for char in raw):
            raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')
        raw = raw.replace('\r\n', '\n')
        if '\r' in raw:
            raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')
        prefix, blocks = _nanolimbo_mapping(raw.split('\n'), 0)
        ping = blocks.get('ping')
        if ping:
            header_value = ping[0].split(':', 1)[1].strip()
            if header_value and not header_value.startswith('#'):
                raise ValueError('NATIVE_NANOLIMBO_CONFIGURATION_INVALID')
            ping_prefix, ping_blocks = _nanolimbo_mapping(ping[1:], 2)
        else:
            ping_prefix = []
            ping_blocks = {'version':['  version: "NanoLimbo 1.14.0"'], 'protocol':['  protocol: -1']}
        ping_blocks['description'] = ['  description: ' + json.dumps(name, ensure_ascii=True)]
        blocks['ping'] = ['ping:', *ping_prefix, *(line for block in ping_blocks.values() for line in block)]
        # Replace the entire bind section; aliases, alternate ports or old interfaces
        # cannot survive alongside the reviewed allocation.
        for key in ['bind', 'maxPlayers', 'logPlayersIp']:
            blocks.pop(key, None)
        managed = ['bind:', '  ip: "0.0.0.0"', '  port: ' + str(int(port)),
                   'maxPlayers: ' + str(int(maximum)), 'logPlayersIp: false']
        lines = [*prefix, *(line for block in blocks.values() for line in block), *managed]
        return ('\n'.join(lines) + '\n').encode('utf-8')

    # The existing runtime primitive bounds the file and rejects unsafe links/FIFOs.
    _managed_file(directory, [], 'settings.yml', update)
