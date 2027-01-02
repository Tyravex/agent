"""Serialize only bounded gameplay preferences and restore panel-owned allocation."""
import re
import xml.etree.ElementTree as ET

PREFERENCES = {
    'MaxLatency': ('int', 50, 5000, '500'),
    'NpcStreamingDistance': ('int', -1, 2000, '500'),
    'PlayerStreamingDistance': ('int', -1, 2000, '-1'),
    'WeatherTimeSync': ('bool', 0, 0, 'true'),
    'KickGodMode': ('bool', 0, 0, 'false'),
    'KickSpamming': ('bool', 0, 0, 'true'),
    'SpamLimit': ('int', 1, 1000, '100'),
}

def text(value, maximum, optional=False):
    if not isinstance(value, str) or (not value and not optional) or value != value.strip():
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    if len(value.encode('utf-8')) > maximum or any(ord(c) < 32 or ord(c) == 127 for c in value):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    return value

def settings(values, port):
    if not isinstance(port, str) or re.fullmatch(r'[1-9][0-9]{3,4}', port) is None or not 1024 <= int(port) <= 65535:
        raise ValueError('NATIVE_GAME_ALLOCATION_INVALID')
    slots=values['MAX_PLAYERS']
    if not isinstance(slots, str) or re.fullmatch(r'[1-9][0-9]?',slots) is None or int(slots)>64:
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    if re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',values['SERVER_NAME']) is None or values['SERVER_LANGUAGE'] not in {'English','Polski','Deutsch'}:
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    return {'Port':port, 'MaxPlayers':slots, 'Name':text(values['SERVER_NAME'],64),
            'Description':text(values['DESCRIPTION'],256,True),
            'WelcomeMessage':text(values['WELCOME_MESSAGE'],512,True),
            'Language':text(values['SERVER_LANGUAGE'],32), 'GameMode':'FreeRoam', 'Website':'',
            'AnnounceSelf':'false','AutoUpdate':'false','UseZeroTier':'false','UseP2P':'false',
            'UseVoice':'false','LogLevel':'1',
            'AllowedUsernameChars':'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz1234567890-_'}

def parse_owner(raw):
    if len(raw)>65536:raise ValueError('RAGECOOP_CONFIGURATION_TOO_LARGE')
    if not raw:return {}
    if b'<!DOCTYPE' in raw.upper() or b'<!ENTITY' in raw.upper() or b'\0' in raw:
        raise ValueError('RAGECOOP_CONFIGURATION_INVALID')
    root=ET.fromstring(raw.decode('utf-8-sig',errors='strict'))
    if root.tag!='Settings' or root.attrib or len(root)>64:raise ValueError('RAGECOOP_CONFIGURATION_INVALID')
    result={}
    for child in root:
        if child.tag in result or child.attrib or len(child):raise ValueError('RAGECOOP_CONFIGURATION_INVALID')
        value=child.text or ''
        text(value,1024,True)
        result[child.tag]=value
    return result

def transform_owner(raw, values, port):
    owner=parse_owner(raw)
    result=settings(values,port)
    for key,(kind,low,high,default) in PREFERENCES.items():
        value=owner.get(key,default)
        if kind=='bool':
            if value not in {'true','false'}:raise ValueError('RAGECOOP_GAMEPLAY_SETTING_INVALID')
        elif re.fullmatch(r'-?(?:0|[1-9][0-9]*)',value) is None or not low<=int(value)<=high:
            raise ValueError('RAGECOOP_GAMEPLAY_SETTING_INVALID')
        result[key]=value
    root=ET.Element('Settings')
    for key,value in result.items():ET.SubElement(root,key).text=value
    ET.indent(root,space='  ')
    return ET.tostring(root,encoding='utf-8',xml_declaration=False)+b'\n'
