"""Extract only compiled Renown EOS fields from bounded Steam metadata, never arbitrary launch flags."""
import re
import shlex


def steam_application(raw, application):
    if not isinstance(raw, bytes) or len(raw)>1048576 or b'\x00' in raw:
        raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
    try:
        text=raw.decode('utf-8-sig')
    except UnicodeDecodeError:
        raise ValueError('RENOWN_VENDOR_METADATA_INVALID') from None
    matches=list(re.finditer(r'(?m)^\s*"'+str(application)+r'"\s*\{',text))
    if len(matches)!=1:
        raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
    position=matches[0].end()
    nodes=0

    def token():
        nonlocal position, nodes
        while position<len(text) and text[position].isspace():
            position+=1
        if position>=len(text):
            raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
        char=text[position];position+=1
        if char in '{}':
            return char, None
        if char!='"':
            raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
        value=[]
        while position<len(text):
            char=text[position];position+=1
            if char=='"':
                nodes+=1
                if nodes>50000:
                    raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
                return 'string',''.join(value)
            if char=='\\' and position<len(text) and text[position] in ('\\','"'):
                char=text[position];position+=1
            value.append(char)
            if len(value)>65536:
                raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
        raise ValueError('RENOWN_VENDOR_METADATA_INVALID')

    def section(depth):
        if depth>32:
            raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
        result={};seen=set()
        while True:
            kind,key=token()
            if kind=='}':
                return result
            if kind!='string' or key.casefold() in seen:
                raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
            seen.add(key.casefold())
            kind,value=token()
            if kind=='{':
                value=section(depth+1)
            elif kind!='string':
                raise ValueError('RENOWN_VENDOR_METADATA_INVALID')
            result[key]=value
    return section(0)


def renown_vendor_fields(raw):
    app=steam_application(raw,1512690)
    candidates=[]
    try:
        launch=app['config']['launch']
        for item in launch.values():
            if item.get('config',{}).get('oslist')=='linux':
                candidates.append(item)
        if len(candidates)!=1 or candidates[0]['executable']!='Renown_CombatServer.sh':
            raise ValueError()
        fields={}
        for argument in shlex.split(candidates[0]['arguments'],posix=True):
            if argument in ('-stat','-log','-newconsole'):
                continue
            prefix='-ini:Engine:[EpicOnlineServices]:'
            if not argument.startswith(prefix) or '=' not in argument[len(prefix):]:
                raise ValueError()
            key,value=argument[len(prefix):].split('=',1)
            if key not in ('DedicatedServerClientId','DedicatedServerClientSecret') or key in fields:
                raise ValueError()
            if re.fullmatch(r'[A-Za-z0-9._~+/-]{16,512}={0,2}',value) is None:
                raise ValueError()
            fields[key]=value
        if set(fields)!= {'DedicatedServerClientId','DedicatedServerClientSecret'}:
            raise ValueError()
        return fields
    except (AttributeError,KeyError,TypeError,ValueError):
        raise ValueError('RENOWN_VENDOR_METADATA_INVALID') from None

"""Keep distribution integration values in bounded private files, outside launch arguments."""
import json
import os
import stat


def _renown_unique_json(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("RENOWN_VENDOR_METADATA_INVALID")
        result[key] = value
    return result


def _renown_validate_vendor(fields):
    if not isinstance(fields, dict) or set(fields) != {"DedicatedServerClientId", "DedicatedServerClientSecret"}:
        raise ValueError("RENOWN_VENDOR_METADATA_INVALID")
    if any(not isinstance(value, str) or re.fullmatch(r"[A-Za-z0-9._~+/-]{16,512}={0,2}", value) is None
           for value in fields.values()):
        raise ValueError("RENOWN_VENDOR_METADATA_INVALID")
    return fields


def setup_renown_vendor(source, base):
    descriptor = os.open(source, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(descriptor, "rb") as stream:
        metadata = os.fstat(stream.fileno())
        if not stat.S_ISREG(metadata.st_mode) or metadata.st_size > 1048576:
            raise ValueError("RENOWN_VENDOR_METADATA_INVALID")
        raw = stream.read(1048577)
    fields = _renown_validate_vendor(renown_vendor_fields(raw))
    _managed_file(base, [".tyravex-renown"], "vendor-auth.json",
                  lambda _old: (json.dumps(fields, sort_keys=True) + "\n").encode())


def load_renown_vendor(base):
    result = {}
    def validate(raw):
        try:
            fields = _renown_validate_vendor(json.loads(raw, object_pairs_hook=_renown_unique_json))
        except (ValueError, TypeError):
            raise ValueError("RENOWN_VENDOR_METADATA_INVALID") from None
        result.update(fields)
        return (json.dumps(fields, sort_keys=True) + "\n").encode()
    _managed_file(base, [".tyravex-renown"], "vendor-auth.json", validate)
    return result
