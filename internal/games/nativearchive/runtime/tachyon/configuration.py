"""Keep the allocation and remote-reset policy fixed while retaining bounded preferences."""
import re

PREFERENCES={
    'STAR_DENSITY':(0,100),
    'HYPERSPACE_TIME':(1,60),
    'HYPERSPACE_TIME_LIMIT':(10,600),
}


def integer(value,minimum,maximum):
    if not isinstance(value,str) or re.fullmatch(r'0|[1-9][0-9]*',value) is None or not minimum<=int(value)<=maximum:
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    return value


def parse(raw):
    if len(raw)>32768 or b'\0' in raw:raise ValueError('TACHYON_CONFIGURATION_INVALID')
    result={}
    for line in raw.decode('utf-8-sig',errors='strict').splitlines():
        line=line.strip()
        if not line or line.startswith('--'):continue
        key,separator,value=line.partition('=')
        if (not separator or re.fullmatch(r'[A-Z][A-Z0-9_]{0,63}',key) is None
            or key in result or len(value.encode())>128 or any(ord(c)<32 or ord(c)==127 for c in value)):
            raise ValueError('TACHYON_CONFIGURATION_INVALID')
        result[key]=value
        if len(result)>256:raise ValueError('TACHYON_CONFIGURATION_INVALID')
    return result


def transform(defaults,owner,values,port):
    result=parse(defaults);previous=parse(owner)
    if not {'SERVER_PORT','ALLOW_SERVER_RESET','AUTOSAVE_TIME','LEVEL_TIMEOUT_TIME'}<=result.keys():
        raise ValueError('TACHYON_DEFAULT_CONFIGURATION_INVALID')
    for key,(low,high) in PREFERENCES.items():
        if key in previous:result[key]=integer(previous[key],low,high)
    result.update(SERVER_PORT=integer(port,1024,65535),ALLOW_SERVER_RESET='0',
                  AUTOSAVE_TIME=integer(values['AUTOSAVE_SECONDS'],30,3600),
                  LEVEL_TIMEOUT_TIME=integer(values['LEVEL_TIMEOUT_SECONDS'],10,3600))
    if int(result['HYPERSPACE_TIME_LIMIT'])<int(result['HYPERSPACE_TIME']):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    return ('-- Tyravex managed allocation; edit ordinary preferences while stopped.\n'+
            ''.join(key+'='+value+'\n' for key,value in result.items())).encode()
