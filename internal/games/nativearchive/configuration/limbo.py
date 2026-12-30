"""Preserve owner Java properties while applying final, panel-owned lobby settings."""
import json
import re


def configure_limbo(directory, values, port):
    def update(previous):
        # Preserve the byte encoding expected by Java Properties; managed values remain ASCII escaped.
        text = previous.decode('iso-8859-1')
        kept = []
        for line in text.splitlines():
            if any(ord(c) < 32 and c != '\t' for c in line) or '\x7f' in line:
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            # Reject continuations before appending final keys, so an owner line cannot swallow allocation.
            if (len(line)-len(line.rstrip('\\'))) % 2:
                raise ValueError('NATIVE_LIMBO_PROPERTIES_CONTINUATION_UNSUPPORTED')
            if not re.match(r'^\s*(server-port|server-ip|max-players|motd|log-player-ip-addresses)(?:\s*[:=]|\s+|$)', line):
                kept.append(line)
        motd = json.dumps({'text':values['SERVER_NAME']}, ensure_ascii=True, separators=(',',':'))
        # Properties consumes backslashes before the application JSON parser sees this value.
        escaped = motd.replace('\\','\\\\')
        managed = ['server-ip=0.0.0.0', 'server-port='+port, 'max-players='+values['MAX_PLAYERS'],
                   'motd='+escaped, 'log-player-ip-addresses=false']
        return ('\n'.join(kept+managed)+'\n').encode('iso-8859-1')
    _managed_file(directory, [], 'server.properties', update)
